package task

import (
	"context"
	"fmt"
	"image"
	"log"
	"sync"
	"time"

	actionpkg "useless-agent/internal/action"
	"useless-agent/internal/config"
	executionengine "useless-agent/internal/execution-engine"
	_ "useless-agent/internal/execution-engine/concept-space/v1" // register the Concept space engine
	_ "useless-agent/internal/execution-engine/default/v1"       // register the Default engine
	"useless-agent/internal/llm"
	"useless-agent/internal/mouse"
	"useless-agent/internal/screenshot"
	"useless-agent/internal/storage"
	"useless-agent/internal/token"
	"useless-agent/internal/websocket"
	"useless-agent/pkg/x11"
)

// Task status constants.
const (
	StatusQueued     = "in-the-queue"
	StatusInProgress = "in-progress"
	StatusCompleted  = "completed"
	StatusBroken     = "broken"
	StatusCanceled   = "canceled"
)

// Unified task & queue state protected by managerMutex (eliminates lock-order deadlocks).
var (
	managerMutex  sync.Mutex
	tasks         = make(map[string]*Task)
	taskIDCounter int
	taskQueue     = make([]*Task, 0)
	runningTask   *Task
	taskSubtasks  = make(map[string][]SubtaskSnapshot)

	// taskRunner is the function used to execute a dequeued task (overridable in tests).
	taskRunner = runTask
)

// User-assist message management globals
var (
	userAssistMessages = make(map[string]*UserAssistMessage)
	userAssistMutex    sync.RWMutex
)

func isTerminalStatus(status string) bool {
	return status == StatusCompleted || status == StatusBroken || status == StatusCanceled
}

func isValidTransition(from, to string) bool {
	if from == to {
		return true
	}
	if isTerminalStatus(from) {
		return false
	}
	if from == StatusInProgress && to == StatusQueued {
		return false
	}
	return true
}

// CreateTask creates a new task in "in-the-queue" status using the default
// execution engine and notifies clients in order.
func CreateTask(message, provider, model, thinkingLevel, sessionID string) *Task {
	info := executionengine.DefaultInfo()
	return CreateTaskWithEngine(message, provider, model, thinkingLevel, sessionID, info.Name, info.Version)
}

// CreateTaskWithEngine creates a new task in "in-the-queue" status for a
// specific execution engine and notifies clients in order.
func CreateTaskWithEngine(message, provider, model, thinkingLevel, sessionID, engineName, engineVersion string) *Task {
	ctx, cancelFunc := CreateContext()

	managerMutex.Lock()
	taskIDCounter++
	taskID := fmt.Sprintf("task-%d-%d", taskIDCounter, time.Now().Unix())

	t := &Task{
		ID:                     taskID,
		Status:                 StatusQueued,
		Message:                message,
		Provider:               provider,
		Model:                  model,
		ThinkingLevel:          thinkingLevel,
		ExecutionEngine:        engineName,
		ExecutionEngineVersion: engineVersion,
		SessionID:              sessionID,
		CreatedAt:              time.Now(),
		Context:                ctx,
		CancelFunc:             cancelFunc,
	}
	tasks[taskID] = t
	snapshot := *t
	managerMutex.Unlock()

	// Emit initial queued status synchronously before EnqueueTask can transition to in-progress.
	SendTaskUpdate(&snapshot)
	BroadcastExecutionEngineUpdate("taskUpdate", map[string]interface{}{
		"taskId":                 snapshot.ID,
		"status":                 snapshot.Status,
		"message":                snapshot.Message,
		"model":                  snapshot.Model,
		"executionEngine":        snapshot.ExecutionEngine,
		"executionEngineVersion": snapshot.ExecutionEngineVersion,
	})

	return t
}

// UpdateTaskStatus updates the status of a task if the transition is valid and notifies clients.
func UpdateTaskStatus(taskID, status, message string) {
	managerMutex.Lock()
	t, exists := tasks[taskID]
	if !exists {
		managerMutex.Unlock()
		return
	}
	if !isValidTransition(t.Status, status) {
		log.Printf("Ignoring invalid status transition for task %s: %s -> %s", taskID, t.Status, status)
		managerMutex.Unlock()
		return
	}
	t.Status = status
	// The message shown on a task card is always the user's prompt. A message
	// that comes with a terminal status is the reason/summary and is kept as
	// the task's detail; progress messages of non-terminal updates may still
	// replace the message (legacy engines).
	if message != "" {
		if isTerminalStatus(status) {
			if message != t.Message {
				t.Detail = message
			}
		} else {
			t.Message = message
		}
	}
	snapshot := *t
	managerMutex.Unlock()

	SendTaskUpdate(&snapshot)
	BroadcastExecutionEngineUpdate("taskUpdate", map[string]interface{}{
		"taskId":                 snapshot.ID,
		"status":                 snapshot.Status,
		"message":                snapshot.Message,
		"detail":                 snapshot.Detail,
		"model":                  snapshot.Model,
		"executionEngine":        snapshot.ExecutionEngine,
		"executionEngineVersion": snapshot.ExecutionEngineVersion,
	})
}

// GetTask retrieves a task by ID.
func GetTask(taskID string) (*Task, bool) {
	managerMutex.Lock()
	defer managerMutex.Unlock()

	t, exists := tasks[taskID]
	return t, exists
}

// CancelTask cancels a running or queued task.
func CancelTask(taskID string) bool {
	managerMutex.Lock()
	t, exists := tasks[taskID]
	if !exists {
		managerMutex.Unlock()
		return false
	}

	if t.Status != StatusInProgress && t.Status != StatusQueued {
		managerMutex.Unlock()
		return false
	}

	if t.Status == StatusQueued {
		for i, queuedTask := range taskQueue {
			if queuedTask.ID == taskID {
				taskQueue = append(taskQueue[:i], taskQueue[i+1:]...)
				break
			}
		}
	}

	cancelFn := t.CancelFunc
	t.Status = StatusCanceled
	snapshot := *t
	managerMutex.Unlock()

	if cancelFn != nil {
		cancelFn()
	}
	snapshot.Detail = "Task canceled by user"
	t.Detail = snapshot.Detail

	SendTaskUpdate(&snapshot)
	BroadcastExecutionEngineUpdate("taskUpdate", map[string]interface{}{
		"taskId":                 snapshot.ID,
		"status":                 StatusCanceled,
		"message":                snapshot.Message,
		"detail":                 snapshot.Detail,
		"model":                  snapshot.Model,
		"executionEngine":        snapshot.ExecutionEngine,
		"executionEngineVersion": snapshot.ExecutionEngineVersion,
	})

	return true
}

// EnqueueTask adds a task to the queue and starts processing immediately if idle.
func EnqueueTask(t *Task) {
	managerMutex.Lock()
	if isTerminalStatus(t.Status) {
		managerMutex.Unlock()
		return
	}
	taskQueue = append(taskQueue, t)
	log.Printf("Task %s enqueued (queue length: %d)", t.ID, len(taskQueue))
	shouldStart := runningTask == nil
	managerMutex.Unlock()

	if shouldStart {
		ProcessNextTask()
	}
}

// DequeueNextTask gets the next task from the queue.
func DequeueNextTask() *Task {
	managerMutex.Lock()
	defer managerMutex.Unlock()

	if len(taskQueue) == 0 {
		return nil
	}

	t := taskQueue[0]
	taskQueue = taskQueue[1:]
	log.Printf("Task %s dequeued (remaining: %d)", t.ID, len(taskQueue))
	return t
}

// GetQueueLength returns the current queue length.
func GetQueueLength() int {
	managerMutex.Lock()
	defer managerMutex.Unlock()
	return len(taskQueue)
}

// IsTaskRunning checks if a task is currently running.
func IsTaskRunning() bool {
	managerMutex.Lock()
	defer managerMutex.Unlock()
	return runningTask != nil
}

// ProcessNextTask dequeues the next non-canceled task, transitions it to in-progress, and runs it.
func ProcessNextTask() {
	managerMutex.Lock()
	if runningTask != nil {
		managerMutex.Unlock()
		return
	}

	var next *Task
	for len(taskQueue) > 0 {
		candidate := taskQueue[0]
		taskQueue = taskQueue[1:]
		if isTerminalStatus(candidate.Status) {
			log.Printf("Skipping already-terminal task %s (status: %s)", candidate.ID, candidate.Status)
			continue
		}
		next = candidate
		break
	}

	if next == nil {
		managerMutex.Unlock()
		return
	}

	runningTask = next
	next.Status = StatusInProgress
	snapshot := *next
	runner := taskRunner
	log.Printf("Task %s dequeued and starting (remaining in queue: %d)", next.ID, len(taskQueue))
	managerMutex.Unlock()

	// Emit in-progress status synchronously BEFORE launching the execution goroutine.
	SendTaskUpdate(&snapshot)
	BroadcastExecutionEngineUpdate("taskUpdate", map[string]interface{}{
		"taskId":                 snapshot.ID,
		"status":                 snapshot.Status,
		"message":                snapshot.Message,
		"model":                  snapshot.Model,
		"executionEngine":        snapshot.ExecutionEngine,
		"executionEngineVersion": snapshot.ExecutionEngineVersion,
	})

	go func(taskRef *Task) {
		log.Printf("=== GOROUTINE STARTED for task %s ===", taskRef.ID)
		defer func() {
			log.Printf("=== GOROUTINE ENDING for task %s ===", taskRef.ID)
			managerMutex.Lock()
			if runningTask == taskRef {
				runningTask = nil
			}
			hasMore := len(taskQueue) > 0
			managerMutex.Unlock()

			if hasMore {
				ProcessNextTask()
			}
		}()

		runner(taskRef)
	}(next)
}

// CreateContext creates a new context with cancellation.
func CreateContext() (context.Context, context.CancelFunc) {
	return context.WithCancel(context.Background())
}

// SendTaskUpdate sends a task update via WebSocket.
func SendTaskUpdate(t *Task) {
	websocket.SendTaskUpdate(t.ID, t.Status, t.Message, t.Detail, t.Model, t.ThinkingLevel, t.ExecutionEngine, t.ExecutionEngineVersion)
}

// AddUserAssistMessage adds a user-assist message for a task.
func AddUserAssistMessage(taskID, message string) bool {
	userAssistMutex.Lock()
	defer userAssistMutex.Unlock()

	managerMutex.Lock()
	t, exists := tasks[taskID]
	status := ""
	if exists {
		status = t.Status
	}
	managerMutex.Unlock()

	if !exists {
		log.Printf("Task %s not found, cannot add user-assist message", taskID)
		return false
	}

	if status != StatusInProgress {
		log.Printf("Task %s is not in progress (status: %s), ignoring user-assist message", taskID, status)
		return false
	}

	if existingMsg, exists := userAssistMessages[taskID]; exists && !existingMsg.Injected {
		log.Printf("Task %s already has a pending user-assist message, replacing it", taskID)
	}

	userAssistMessages[taskID] = &UserAssistMessage{
		TaskID:    taskID,
		Message:   message,
		CreatedAt: time.Now(),
		Injected:  false,
	}

	log.Printf("Added user-assist message for task %s: %s", taskID, message)
	return true
}

// GetUserAssistMessage gets the next user-assist message for a task and marks it as injected.
func GetUserAssistMessage(taskID string) *UserAssistMessage {
	userAssistMutex.Lock()
	defer userAssistMutex.Unlock()

	msg, exists := userAssistMessages[taskID]
	if !exists || msg.Injected {
		return nil
	}

	msg.Injected = true
	log.Printf("Retrieved and marked user-assist message as injected for task %s: %s", taskID, msg.Message)
	return msg
}

// CleanupUserAssistMessages removes user-assist messages for completed/canceled tasks.
func CleanupUserAssistMessages(taskID string) {
	userAssistMutex.Lock()
	defer userAssistMutex.Unlock()

	delete(userAssistMessages, taskID)
	log.Printf("Cleaned up user-assist messages for task %s", taskID)
}

// GetExecutionState returns the current execution engine state.
func GetExecutionState() *ExecutionState {
	managerMutex.Lock()
	defer managerMutex.Unlock()

	taskList := make([]Task, 0, len(tasks))
	for _, t := range tasks {
		if t != nil {
			taskList = append(taskList, *t)
		}
	}

	var runningTaskID string
	if runningTask != nil {
		runningTaskID = runningTask.ID
	}

	queuedTasks := make([]string, 0, len(taskQueue))
	for _, queuedTask := range taskQueue {
		queuedTasks = append(queuedTasks, queuedTask.ID)
	}

	subtasksOut := make(map[string][]SubtaskSnapshot, len(taskSubtasks))
	for taskID, subs := range taskSubtasks {
		t, exists := tasks[taskID]
		if !exists || len(subs) == 0 {
			continue
		}
		cp := make([]SubtaskSnapshot, len(subs))
		copy(cp, subs)
		// Once a task is no longer running, no subtask can still be executing.
		if t.Status != StatusInProgress {
			for i := range cp {
				if cp[i].IsActive {
					cp[i].IsActive = false
					cp[i].IsCompleted = true
				}
			}
		}
		subtasksOut[taskID] = cp
	}

	return &ExecutionState{
		Tasks:       taskList,
		RunningTask: runningTaskID,
		QueuedTasks: queuedTasks,
		Subtasks:    subtasksOut,
	}
}

// UpdateSubtask sends a subtask update via WebSocket.
func UpdateSubtask(taskID string, subtaskID int, description string, isActive bool, actions []actionpkg.Action) {
	UpdateSubtaskMaps(taskID, subtaskID, description, isActive, actionMaps(actions))
}

// UpdateAction sends an action update via WebSocket.
func UpdateAction(taskID string, subtaskID int, actionIndex int, act actionpkg.Action) {
	UpdateActionMap(taskID, subtaskID, actionIndex, actionpkg.ToVerboseMap(act))
}

// UpdateSubtaskMaps reports a subtask whose actions are already generic maps.
// It is the reporting entrypoint used by pluggable execution engines.
func UpdateSubtaskMaps(taskID string, subtaskID int, description string, isActive bool, actions []map[string]interface{}) {
	serializableActions := make([]interface{}, len(actions))
	for i, act := range actions {
		serializableActions[i] = act
	}

	recordSubtaskUpdateMaps(taskID, subtaskID, description, isActive, actions)
	websocket.SendSubtaskUpdate(taskID, subtaskID, description, isActive, serializableActions)
}

// UpdateActionMap reports a single generic action payload.
func UpdateActionMap(taskID string, subtaskID int, actionIndex int, action map[string]interface{}) {
	recordActionUpdateMap(taskID, subtaskID, actionIndex, action)
	websocket.SendActionUpdate(taskID, subtaskID, actionIndex, action)
}

// actionMaps converts compact engine actions into generic action payloads.
func actionMaps(actions []actionpkg.Action) []map[string]interface{} {
	maps := make([]map[string]interface{}, len(actions))
	for i, act := range actions {
		maps[i] = actionpkg.ToVerboseMap(act)
	}
	return maps
}

// recordSubtaskUpdate maintains the server-side subtask snapshot used by /execution-state.
func recordSubtaskUpdate(taskID string, subtaskID int, description string, isActive bool, actions []actionpkg.Action) {
	recordSubtaskUpdateMaps(taskID, subtaskID, description, isActive, actionMaps(actions))
}

// recordSubtaskUpdateMaps maintains the server-side subtask snapshot used by /execution-state.
func recordSubtaskUpdateMaps(taskID string, subtaskID int, description string, isActive bool, actions []map[string]interface{}) {
	managerMutex.Lock()
	defer managerMutex.Unlock()

	snapshotActions := make([]map[string]interface{}, len(actions))
	copy(snapshotActions, actions)

	list := taskSubtasks[taskID]
	for i := range list {
		if list[i].ID != subtaskID {
			continue
		}
		wasActive := list[i].IsActive
		list[i].Description = description
		list[i].IsActive = isActive
		if !isActive && wasActive {
			list[i].IsCompleted = true
		}
		if len(snapshotActions) > 0 {
			list[i].Actions = snapshotActions
		}
		return
	}

	taskSubtasks[taskID] = append(list, SubtaskSnapshot{
		ID:          subtaskID,
		Description: description,
		IsActive:    isActive,
		IsCompleted: false,
		Actions:     snapshotActions,
	})
}

// recordActionUpdate maintains the server-side action snapshot used by /execution-state.
func recordActionUpdate(taskID string, subtaskID, actionIndex int, act actionpkg.Action) {
	recordActionUpdateMap(taskID, subtaskID, actionIndex, actionpkg.ToVerboseMap(act))
}

// recordActionUpdateMap maintains the server-side action snapshot used by /execution-state.
func recordActionUpdateMap(taskID string, subtaskID, actionIndex int, action map[string]interface{}) {
	managerMutex.Lock()
	defer managerMutex.Unlock()

	list := taskSubtasks[taskID]
	for i := range list {
		if list[i].ID != subtaskID {
			continue
		}
		for len(list[i].Actions) <= actionIndex {
			list[i].Actions = append(list[i].Actions, map[string]interface{}{})
		}
		list[i].Actions[actionIndex] = action
		return
	}
}

// BroadcastExecutionEngineUpdate broadcasts execution engine updates via WebSocket.
func BroadcastExecutionEngineUpdate(updateType string, data interface{}) {
	websocket.SendExecutionEngineUpdate(updateType, data)
}

// runTask executes a dequeued task on its selected execution engine and
// enforces the engine contract: a task always ends in a terminal status.
func runTask(t *Task) {
	engineName := t.ExecutionEngine
	engineVersion := t.ExecutionEngineVersion
	if engineName == "" {
		info := executionengine.DefaultInfo()
		engineName, engineVersion = info.Name, info.Version
	}

	engine, ok := executionengine.Lookup(engineName, engineVersion)
	if !ok {
		UpdateTaskStatus(t.ID, StatusBroken, fmt.Sprintf("Unknown execution engine %q/%q", engineName, engineVersion))
		return
	}

	log.Printf("Task %s running on execution engine %s/%s", t.ID, engineName, engineVersion)

	deps := &executionengine.Dependencies{
		LLM:      llmAccess{},
		Session:  sessionAccess{},
		Reporter: engineReporter{},
	}
	ctx := t.Context
	if ctx == nil {
		ctx = context.Background()
	}
	engineTask := &executionengine.Task{
		ID:            t.ID,
		Message:       t.Message,
		Provider:      t.Provider,
		Model:         t.Model,
		ThinkingLevel: t.ThinkingLevel,
		SessionID:     t.SessionID,
		Context:       ctx,
		CancelFunc:    t.CancelFunc,
	}

	if err := runEngineSafely(engine, ctx, engineTask, deps); err != nil {
		log.Printf("Execution engine %s/%s failed for task %s: %v", engineName, engineVersion, t.ID, err)
		if !isTerminalStatus(taskStatus(t.ID)) {
			UpdateTaskStatus(t.ID, StatusBroken, fmt.Sprintf("Execution engine error: %v", err))
		}
	}

	// Enforce the contract even if the engine returned normally without a
	// terminal report.
	if !isTerminalStatus(taskStatus(t.ID)) {
		UpdateTaskStatus(t.ID, StatusBroken, "Execution engine exited without reporting a terminal state")
	}
}

// runEngineSafely invokes an engine and converts panics into errors.
func runEngineSafely(engine executionengine.Engine, ctx context.Context, task *executionengine.Task, deps *executionengine.Dependencies) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("execution engine panicked: %v", r)
		}
	}()
	return engine.Run(ctx, task, deps)
}

// taskStatus reads a task status under the manager lock.
func taskStatus(taskID string) string {
	managerMutex.Lock()
	defer managerMutex.Unlock()
	if t, ok := tasks[taskID]; ok {
		return t.Status
	}
	return ""
}

// llmAccess exposes the configured LLM providers to execution engines.
type llmAccess struct{}

func (llmAccess) Client(provider, model string) (llm.Client, string, error) {
	return llm.GetClientFor(provider, model)
}

// sessionAccess exposes the local session screen and artifacts to engines.
type sessionAccess struct{}

func (sessionAccess) CaptureScreenshot(ctx context.Context) (image.Image, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return screenshot.CaptureX11Screenshot()
}

func (sessionAccess) CursorPosition() (int, int) {
	return mouse.GetCursorPosition()
}

func (sessionAccess) CursorPositionJSON() (string, error) {
	return mouse.GetCursorPositionJSON()
}

func (sessionAccess) WindowsJSON(ctx context.Context) (string, error) {
	if ctx != nil && ctx.Err() != nil {
		return "", ctx.Err()
	}
	return x11.GetX11WindowsWithDisplay(*config.Display)
}

func (sessionAccess) PrepareArtifactsDir(taskID string) (string, error) {
	return storage.GetTaskArtifactsDir(taskID)
}

// engineReporter adapts the host's task state, UI events and statistics to the
// reporting contract enforced for every execution engine.
type engineReporter struct{}

func (engineReporter) UpdateTaskStatus(taskID, status, message string) {
	UpdateTaskStatus(taskID, status, message)
}

func (engineReporter) UpdateSubtask(taskID string, subtaskID int, description string, isActive bool, actions []map[string]interface{}) {
	UpdateSubtaskMaps(taskID, subtaskID, description, isActive, actions)
}

func (engineReporter) UpdateAction(taskID string, subtaskID int, actionIndex int, action map[string]interface{}) {
	UpdateActionMap(taskID, subtaskID, actionIndex, action)
}

func (engineReporter) Emit(updateType string, data interface{}) {
	websocket.SendExecutionEngineUpdate(updateType, data)
}

func (engineReporter) AddTokens(tokens int) {
	token.AddTokensAndSendUpdate(tokens)
}

func (engineReporter) GetUserAssist(taskID string) (string, bool) {
	msg := GetUserAssistMessage(taskID)
	if msg == nil {
		return "", false
	}
	return msg.Message, true
}

func (engineReporter) CleanupUserAssist(taskID string) {
	CleanupUserAssistMessages(taskID)
}
