// Package defaultengine implements the Default execution engine, version 1.
//
// This is the engine that used to live in internal/task. It plans a goal into
// subtasks, drives an observe -> LLM -> act loop, verifies each subtask and the
// main goal, and replans when verification fails.
package defaultengine

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"log"
	"strings"

	"internal/vision"
	actionpkg "useless-agent/internal/action"
	executionengine "useless-agent/internal/execution-engine"
	imagepkg "useless-agent/internal/image"
	"useless-agent/internal/ocr"
	"useless-agent/internal/screenshot"
)

const (
	maxTotalIterations   int64 = 40
	maxSubtaskIterations int64 = 12
	maxReplanAttempts          = 3
)

// Task is the host's engine-agnostic task description.
type Task = executionengine.Task

// SubTask represents a subtask in goal breakdown.
type SubTask struct {
	Id          int    `json:"id"`
	Description string `json:"description"`
}

// PromptLog represents a log of prompts used in task execution.
type PromptLog struct {
	Iteration int64  `json:"iteration"`
	Message   string `json:"message"`
}

// ScreenObservation holds a complete snapshot of the desktop state for one step.
type ScreenObservation struct {
	Screenshot         image.Image
	Grayscale          *image.Gray
	ColorsDistribution string
	X11WindowsJSON     string
	DetectedWindows    string
	OCRResultsJSON     string
	TextChangesJSON    string
	TextChangesSummary string
	BoundingBoxesJSON  string
	CursorPositionJSON string
	OCRNearCursorJSON  string
}

// ActionBatchResult captures the outcome of executing one LLM-generated action batch.
type ActionBatchResult struct {
	ReportedComplete bool // True when the subtask explicitly issued stopIteration ("st").
}

// CompletionReport carries the context when a subtask or task reports completion via callback.
type CompletionReport struct {
	TaskID            string
	SubtaskID         int
	SubtaskDesc       string
	Iteration         int64
	ActionsJSON       string
	ColorsBefore      string
	PrevCursorPosJSON string
}

// ExecutionDeps encapsulates external dependencies of the execution engine for modularity and testability.
type ExecutionDeps struct {
	PrepareArtifactsDir   func(taskID string) (string, error)
	CaptureObservation    func(ctx context.Context, task *Task, previousOCR string, iteration int64, includeCursorOCR bool) (*ScreenObservation, error)
	GetCursorPositionJSON func() (string, error)
	BreakGoalIntoSubtasks func(ctx context.Context, provider, model, thinkingLevel, goal string) ([]SubTask, error)
	ReplanSubtasks        func(ctx context.Context, provider, model, thinkingLevel, mainGoal string, completedSubtasks []string, verifierFeedback, ocrJSON, windowsJSON string) ([]SubTask, error)
	SendMessageToLLM      func(ctx context.Context, provider, model, thinkingLevel, artifactsDir, prompt, bboxes, ocrContext, ocrDelta, prevExecutedCommands string, iteration int64, prevCursorPosJSONString, allWindowsJSONString, x11WindowsData, colorsDistribution string) ([]actionpkg.Action, string, error)
	ExecuteActions        func(ctx context.Context, task *Task, subtaskID int, actions []actionpkg.Action, onComplete func()) (ActionBatchResult, error)
	VerifySubtask         func(ctx context.Context, provider, model, thinkingLevel, subtaskGoal, bboxes, ocrJSON, ocrDelta, ocrDeltaAbstract, prevActionsJSON string, iteration int64, prevCursorPos, allWindowsJSON, currentCursorPos, ocrNearCursor, colorsBefore, colorsAfter string) (bool, string, string)
	VerifyMainGoal        func(ctx context.Context, provider, model, thinkingLevel, mainGoal string, completedSubtasks []string, bboxes, ocrJSON, ocrDelta, ocrDeltaAbstract, prevActionsJSON string, iteration int64, prevCursorPos, allWindowsJSON, currentCursorPos, ocrNearCursor, colorsBefore, colorsAfter string) (bool, string, string)
	UpdateTaskStatus      func(taskID, status, message string)
	UpdateSubtask         func(taskID string, subtaskID int, description string, isActive bool, actions []actionpkg.Action)
	UpdateAction          func(taskID string, subtaskID int, actionIndex int, act actionpkg.Action)
	BroadcastUpdate       func(updateType string, data interface{})
	AddTokens             func(tokens int)
	CleanupUserAssist     func(taskID string)
	GetUserAssist         func(taskID string) (string, bool)
}

// DefaultEngine adapts the engine to the pluggable execution-engine contract.
type DefaultEngine struct{}

// New returns the Default execution engine implementation.
func New() executionengine.Engine { return DefaultEngine{} }

// Info returns the engine identity.
func (DefaultEngine) Info() executionengine.Info {
	return executionengine.Info{
		Name:        "Default",
		Version:     "1",
		Description: "Plan subtasks, act, verify and replan until the main goal is achieved.",
		IsDefault:   true,
	}
}

// Run executes the engine with host-provided capabilities.
func (DefaultEngine) Run(ctx context.Context, task *executionengine.Task, deps *executionengine.Dependencies) error {
	if deps == nil {
		return fmt.Errorf("execution engine dependencies are nil")
	}
	if deps.LLM == nil || deps.Session == nil || deps.Reporter == nil {
		return fmt.Errorf("execution engine dependencies are incomplete: LLM, Session and Reporter are required")
	}
	if task == nil {
		return fmt.Errorf("execution engine task is nil")
	}
	e := &Engine{llm: deps.LLM, session: deps.Session}
	e.deps = newProductionDeps(e, deps)
	e.run(task)
	return nil
}

func init() {
	executionengine.Register(New())
}

// newProductionDeps wires the host capabilities into the engine's internal
// dependency functions. Tests construct ExecutionDeps directly instead.
func newProductionDeps(e *Engine, host *executionengine.Dependencies) ExecutionDeps {
	reporter := host.Reporter
	session := host.Session
	return ExecutionDeps{
		PrepareArtifactsDir:   session.PrepareArtifactsDir,
		CaptureObservation:    e.captureScreenObservation,
		GetCursorPositionJSON: session.CursorPositionJSON,
		BreakGoalIntoSubtasks: e.breakGoalIntoSubtasks,
		ReplanSubtasks:        e.replanSubtasks,
		SendMessageToLLM:      e.sendMessageToLLM,
		ExecuteActions:        e.executeSubtaskActions,
		VerifySubtask:         e.isGoalAchieved,
		VerifyMainGoal:        e.isMainGoalAchieved,
		UpdateTaskStatus:      reporter.UpdateTaskStatus,
		UpdateSubtask: func(taskID string, subtaskID int, description string, isActive bool, actions []actionpkg.Action) {
			reporter.UpdateSubtask(taskID, subtaskID, description, isActive, actionMaps(actions))
		},
		UpdateAction: func(taskID string, subtaskID int, actionIndex int, act actionpkg.Action) {
			reporter.UpdateAction(taskID, subtaskID, actionIndex, actionpkg.ToVerboseMap(act))
		},
		BroadcastUpdate:   reporter.Emit,
		AddTokens:         reporter.AddTokens,
		CleanupUserAssist: reporter.CleanupUserAssist,
		GetUserAssist:     reporter.GetUserAssist,
	}
}

// Engine orchestrates task planning, subtask execution, callback-driven verification, and replanning.
type Engine struct {
	deps    ExecutionDeps
	llm     executionengine.LLM
	session executionengine.Session
}

// NewEngine constructs a new execution Engine with the provided dependencies.
func NewEngine(deps ExecutionDeps) *Engine {
	return &Engine{deps: deps}
}

type executionState struct {
	task              *Task
	goal              string
	artifactsDir      string
	iteration         int64
	nextSubtaskID     int
	previousOCRText   string
	prevActionsJSON   string
	prevCursorPosJSON string
	completedSubtasks []string
	lastObs           *ScreenObservation
	lastReport        CompletionReport
	terminalReported  bool
}

// run executes the full AGI loop for a task and guarantees a terminal status
// is reported to the host.
func (e *Engine) run(task *Task) {
	log.Printf("=== EXECUTING TASK %s ===", task.ID)
	log.Printf("Task message: %s (provider: %s, model: %s)", task.Message, task.Provider, task.Model)

	state := &executionState{
		task:          task,
		goal:          task.Message,
		iteration:     1,
		nextSubtaskID: 1,
	}

	defer func() {
		e.deps.CleanupUserAssist(task.ID)
		if r := recover(); r != nil {
			log.Printf("Panic during task %s execution: %v", task.ID, r)
			if !state.terminalReported {
				e.reportFailed(state, fmt.Sprintf("Internal execution error: %v", r))
			}
			return
		}
		if !state.terminalReported {
			if task.Context.Err() != nil {
				e.reportCanceled(state, "at exit")
			} else {
				e.reportFailed(state, "Task ended without reaching a terminal completion state")
			}
		}
	}()

	if dir, err := e.deps.PrepareArtifactsDir(task.ID); err != nil {
		log.Printf("Warning: failed to prepare artifacts dir for task %s: %v", task.ID, err)
	} else {
		state.artifactsDir = dir
		log.Printf("Task artifacts directory: %s", dir)
	}

	if e.isCanceled(state, "before planning") {
		return
	}

	state.prevCursorPosJSON, _ = e.deps.GetCursorPositionJSON()

	subtasks, ok := e.planInitialSubtasks(state)
	if !ok {
		return
	}

	for replanAttempt := 0; replanAttempt <= maxReplanAttempts; replanAttempt++ {
		if e.isCanceled(state, "at start of AGI loop") {
			return
		}

		for _, subtask := range subtasks {
			completed, aborted := e.runSubtask(state, subtask)
			if aborted {
				return
			}
			if !completed {
				if state.iteration > maxTotalIterations {
					e.reportFailed(state, fmt.Sprintf("Task exceeded maximum iteration limit (%d) before achieving main goal", maxTotalIterations))
					return
				}
				// Stop executing stale static subtasks and let the main-goal verifier + replanner adapt.
				break
			}
		}

		if e.isCanceled(state, "before main goal verification") {
			return
		}

		mainAchieved, verdictDesc, nextPrompt, err := e.onTaskReportedComplete(state)
		if err != nil {
			if e.isCanceled(state, "during main goal verification") {
				return
			}
			e.reportFailed(state, fmt.Sprintf("Main goal verification failed: %v", err))
			return
		}

		log.Printf("Main goal verdict (achieved=%v, replanAttempt=%d/%d): %s", mainAchieved, replanAttempt, maxReplanAttempts, verdictDesc)
		if mainAchieved {
			e.reportCompleted(state)
			return
		}

		if state.iteration > maxTotalIterations || replanAttempt >= maxReplanAttempts {
			e.reportFailed(state, fmt.Sprintf("Main goal not achieved after %d replan attempts: %s", replanAttempt, verdictDesc))
			return
		}

		nextSubtasks, ok := e.replan(state, verdictDesc, nextPrompt)
		if !ok {
			return
		}
		subtasks = nextSubtasks
	}
}

func (e *Engine) planInitialSubtasks(state *executionState) ([]SubTask, bool) {
	task := state.task
	subtasks, err := e.deps.BreakGoalIntoSubtasks(task.Context, task.Provider, task.Model, task.ThinkingLevel, state.goal)
	if err != nil {
		if e.isCanceled(state, "during goal breakdown") {
			return nil, false
		}
		log.Printf("Failed to break down goal into subtasks: %v. Falling back to single subtask.", err)
		subtasks = []SubTask{{Id: 1, Description: state.goal}}
	}
	if len(subtasks) == 0 {
		log.Printf("Goal breakdown returned 0 subtasks for task %s; falling back to main goal.", task.ID)
		subtasks = []SubTask{{Id: 1, Description: state.goal}}
	}

	e.registerSubtasks(state, subtasks)
	return subtasks, true
}

func (e *Engine) replan(state *executionState, verdictDesc, nextPrompt string) ([]SubTask, bool) {
	task := state.task
	feedback := verdictDesc
	if strings.TrimSpace(nextPrompt) != "" {
		feedback = strings.TrimSpace(verdictDesc + "\nSuggested next step: " + nextPrompt)
	}

	var ocrJSON, windowsJSON string
	if state.lastObs != nil {
		ocrJSON = state.lastObs.OCRResultsJSON
		windowsJSON = state.lastObs.DetectedWindows
	}

	nextSubtasks, err := e.deps.ReplanSubtasks(
		task.Context,
		task.Provider,
		task.Model,
		task.ThinkingLevel,
		state.goal,
		state.completedSubtasks,
		feedback,
		ocrJSON,
		windowsJSON,
	)
	if err != nil {
		if e.isCanceled(state, "during replanning") {
			return nil, false
		}
		log.Printf("Replanning failed: %v", err)
	}
	if len(nextSubtasks) == 0 {
		fallbackDesc := strings.TrimSpace(nextPrompt)
		if fallbackDesc == "" {
			fallbackDesc = state.goal
		}
		nextSubtasks = []SubTask{{Description: fallbackDesc}}
	}

	e.registerSubtasks(state, nextSubtasks)
	return nextSubtasks, true
}

func (e *Engine) registerSubtasks(state *executionState, subtasks []SubTask) {
	for i := range subtasks {
		subtasks[i].Id = state.nextSubtaskID
		state.nextSubtaskID++
		e.deps.UpdateSubtask(state.task.ID, subtasks[i].Id, subtasks[i].Description, false, []actionpkg.Action{})
	}
}

// runSubtask runs a single subtask until it explicitly reports completion (via stopIteration callback)
// and passes LLM verification, or until its iteration budget is exhausted.
func (e *Engine) runSubtask(state *executionState, subtask SubTask) (completed bool, aborted bool) {
	task := state.task
	var (
		nextPrompt string
		promptLog  = []PromptLog{{Iteration: 0, Message: subtask.Description}}
	)

	for subtaskIter := int64(0); subtaskIter < maxSubtaskIterations && state.iteration <= maxTotalIterations; subtaskIter++ {
		if e.isCanceled(state, "at start of subtask iteration") {
			return false, true
		}

		beforeObs, err := e.deps.CaptureObservation(task.Context, task, state.previousOCRText, state.iteration, false)
		if err != nil {
			if e.isCanceled(state, "during pre-action observation") {
				return false, true
			}
			e.reportFailed(state, fmt.Sprintf("Failed to capture screenshot: %v", err))
			return false, true
		}
		state.previousOCRText = beforeObs.OCRResultsJSON

		log.Printf("iteration %d (subtask %d, attempt %d/%d), main goal: %s", state.iteration, subtask.Id, subtaskIter+1, maxSubtaskIterations, state.goal)
		log.Printf("iteration %d, current subtask: %s", state.iteration, subtask.Description)

		userAssistMessage, _ := e.deps.GetUserAssist(task.ID)
		activePrompt := buildSubtaskPrompt(state.goal, subtask.Description, nextPrompt, userAssistMessage)
		historyContext := buildHistoryContext(state.prevActionsJSON, promptLog)

		actions, actionsJSON, llmErr := e.deps.SendMessageToLLM(
			task.Context,
			task.Provider,
			task.Model,
			task.ThinkingLevel,
			state.artifactsDir,
			activePrompt,
			beforeObs.BoundingBoxesJSON,
			beforeObs.OCRResultsJSON,
			beforeObs.TextChangesSummary,
			historyContext,
			state.iteration,
			state.prevCursorPosJSON,
			beforeObs.DetectedWindows,
			beforeObs.X11WindowsJSON,
			beforeObs.ColorsDistribution,
		)

		e.emitSubtaskState(task.ID, subtask, true, actions)

		if llmErr != nil {
			if e.isCanceled(state, "during LLM communication") {
				return false, true
			}
			log.Printf("LLM communication failed for task %s: %v", task.ID, llmErr)
			e.reportFailed(state, fmt.Sprintf("Failed to communicate with LLM: %s", truncateForLog(llmErr.Error(), 300)))
			return false, true
		}

		// Execute actions. An explicit stopIteration ("st") triggers subtask
		// verification. Verification is also triggered when the model produced
		// nothing actionable (an empty batch or only wait actions): then the
		// post-action screen state is the only thing left to check, and
		// looping would just repeat the same expensive iteration.
		reportedComplete := false
		var reuseObs *ScreenObservation
		if len(actions) == 0 {
			reportedComplete = true
			reuseObs = beforeObs
		} else {
			batchResult, execErr := e.deps.ExecuteActions(task.Context, task, subtask.Id, actions, func() {
				reportedComplete = true
			})
			if execErr != nil {
				if e.isCanceled(state, "during action execution") {
					return false, true
				}
				log.Printf("Error executing actions for subtask %d: %v", subtask.Id, execErr)
			}
			if batchResult.ReportedComplete {
				reportedComplete = true
			}
			if onlyStopIteration(actions) {
				// Nothing changed on screen, so the pre-action observation is
				// still valid for verification.
				reuseObs = beforeObs
			}
			if !reportedComplete && onlyWaitActions(actions) {
				reportedComplete = true
			}
		}

		report := CompletionReport{
			TaskID:            task.ID,
			SubtaskID:         subtask.Id,
			SubtaskDesc:       subtask.Description,
			Iteration:         state.iteration,
			ActionsJSON:       actionsJSON,
			ColorsBefore:      beforeObs.ColorsDistribution,
			PrevCursorPosJSON: state.prevCursorPosJSON,
		}
		state.lastReport = report
		state.prevActionsJSON = actionsJSON
		state.iteration++

		// Do NOT verify prematurely if the subtask has not signaled completion yet.
		if !reportedComplete {
			if cursorPos, err := e.deps.GetCursorPositionJSON(); err == nil {
				state.prevCursorPosJSON = cursorPos
			}
			log.Printf("Subtask %d has not reported completion (no stopIteration); continuing execution.", subtask.Id)
			continue
		}

		// Subtask reported completion (explicitly or by having nothing left to do) -> verify.
		verified, verdictDesc, retryPrompt, afterObs, verifyErr := e.onSubtaskReportedComplete(state, report, reuseObs)
		if verifyErr != nil {
			if e.isCanceled(state, "during subtask verification") {
				return false, true
			}
			e.reportFailed(state, fmt.Sprintf("Subtask verification failed: %v", verifyErr))
			return false, true
		}

		state.lastObs = afterObs
		state.previousOCRText = afterObs.OCRResultsJSON
		state.prevCursorPosJSON = afterObs.CursorPositionJSON

		log.Printf("Subtask %d completion verdict (verified=%v): %s", subtask.Id, verified, verdictDesc)
		if verified {
			state.completedSubtasks = append(state.completedSubtasks, subtask.Description)
			e.emitSubtaskState(task.ID, subtask, false, actions)
			return true, false
		}

		// Subtask reported completion prematurely; feed verifier guidance back for the next iteration.
		nextPrompt = retryPrompt
		if strings.TrimSpace(nextPrompt) == "" {
			nextPrompt = verdictDesc
		}
		if strings.TrimSpace(nextPrompt) != "" {
			promptLog = append(promptLog, PromptLog{Iteration: report.Iteration, Message: nextPrompt})
		}
	}

	log.Printf("Subtask %d (%s) did not complete within iteration budget.", subtask.Id, subtask.Description)
	e.emitSubtaskState(task.ID, subtask, false, []actionpkg.Action{})
	return false, false
}

// onlyStopIteration reports whether the batch contains nothing but
// stopIteration, meaning the screen state is unchanged since the pre-action
// observation.
func onlyStopIteration(actions []actionpkg.Action) bool {
	hasStop := false
	for _, a := range actions {
		if a.IsStop() {
			hasStop = true
			continue
		}
		return false
	}
	return hasStop
}

// onlyWaitActions reports whether the batch contains only wait actions (and
// optionally stopIteration). The model produced no state-changing action, so
// the subtask should be verified instead of repeating the iteration.
func onlyWaitActions(actions []actionpkg.Action) bool {
	if len(actions) == 0 {
		return true
	}
	for _, a := range actions {
		if a.IsStop() {
			continue
		}
		if actionpkg.DefaultRegistry().ResolveCode(a.Code) == actionpkg.CodeNop {
			continue
		}
		return false
	}
	return true
}

// onSubtaskReportedComplete is the completion callback invoked when a subtask
// issues stopIteration ("st") or has nothing actionable left to do. When
// reuseObs is non-nil the screen state did not change since that observation,
// so the expensive recapture is skipped.
func (e *Engine) onSubtaskReportedComplete(state *executionState, report CompletionReport, reuseObs *ScreenObservation) (bool, string, string, *ScreenObservation, error) {
	task := state.task
	afterObs := reuseObs
	if afterObs == nil {
		var err error
		afterObs, err = e.deps.CaptureObservation(task.Context, task, state.previousOCRText, state.iteration, true)
		if err != nil {
			return false, "", "", nil, err
		}
	}

	verified, verdictDesc, retryPrompt := e.deps.VerifySubtask(
		task.Context,
		task.Provider,
		task.Model,
		task.ThinkingLevel,
		report.SubtaskDesc,
		afterObs.BoundingBoxesJSON,
		afterObs.OCRResultsJSON,
		afterObs.TextChangesJSON,
		afterObs.TextChangesSummary,
		report.ActionsJSON,
		report.Iteration,
		report.PrevCursorPosJSON,
		afterObs.DetectedWindows,
		afterObs.CursorPositionJSON,
		afterObs.OCRNearCursorJSON,
		report.ColorsBefore,
		afterObs.ColorsDistribution,
	)
	if task.Context.Err() != nil {
		return false, "", "", afterObs, task.Context.Err()
	}
	return verified, verdictDesc, retryPrompt, afterObs, nil
}

// onTaskReportedComplete is the completion callback invoked after a subtask batch finishes to judge the main goal.
func (e *Engine) onTaskReportedComplete(state *executionState) (bool, string, string, error) {
	task := state.task
	obs := state.lastObs
	colorsBefore := state.lastReport.ColorsBefore
	if obs == nil {
		var err error
		obs, err = e.deps.CaptureObservation(task.Context, task, state.previousOCRText, state.iteration, true)
		if err != nil {
			return false, "", "", err
		}
		state.lastObs = obs
		colorsBefore = obs.ColorsDistribution
	}

	verified, verdictDesc, nextPrompt := e.deps.VerifyMainGoal(
		task.Context,
		task.Provider,
		task.Model,
		task.ThinkingLevel,
		state.goal,
		state.completedSubtasks,
		obs.BoundingBoxesJSON,
		obs.OCRResultsJSON,
		obs.TextChangesJSON,
		obs.TextChangesSummary,
		state.lastReport.ActionsJSON,
		state.iteration,
		state.lastReport.PrevCursorPosJSON,
		obs.DetectedWindows,
		obs.CursorPositionJSON,
		obs.OCRNearCursorJSON,
		colorsBefore,
		obs.ColorsDistribution,
	)
	if task.Context.Err() != nil {
		return false, "", "", task.Context.Err()
	}
	return verified, verdictDesc, nextPrompt, nil
}

func (e *Engine) emitSubtaskState(taskID string, subtask SubTask, isActive bool, actions []actionpkg.Action) {
	e.deps.UpdateSubtask(taskID, subtask.Id, subtask.Description, isActive, actions)
	e.deps.BroadcastUpdate("subtaskUpdate", map[string]interface{}{
		"taskId":      taskID,
		"subtaskId":   subtask.Id,
		"description": subtask.Description,
		"isActive":    isActive,
	})
}

func (e *Engine) reportCompleted(state *executionState) {
	log.Println("GOAL ACHIEVED! breaking AGIloop...")
	state.terminalReported = true
	e.deps.UpdateTaskStatus(state.task.ID, "completed", state.task.Message)
	e.deps.BroadcastUpdate("completionEvent", map[string]interface{}{
		"taskId": state.task.ID,
		"event":  "completed",
	})
}

func (e *Engine) reportFailed(state *executionState, reason string) {
	log.Printf("Task %s failed: %s", state.task.ID, reason)
	state.terminalReported = true
	e.deps.UpdateTaskStatus(state.task.ID, "broken", reason)
	e.deps.BroadcastUpdate("completionEvent", map[string]interface{}{
		"taskId": state.task.ID,
		"event":  "broken",
	})
}

func (e *Engine) reportCanceled(state *executionState, stage string) {
	log.Printf("Task %s canceled %s", state.task.ID, stage)
	state.terminalReported = true
	e.deps.UpdateTaskStatus(state.task.ID, "canceled", "Task canceled by user")
	e.deps.BroadcastUpdate("completionEvent", map[string]interface{}{
		"taskId": state.task.ID,
		"event":  "canceled",
	})
}

func (e *Engine) isCanceled(state *executionState, stage string) bool {
	select {
	case <-state.task.Context.Done():
		if !state.terminalReported {
			e.reportCanceled(state, stage)
		}
		return true
	default:
		return false
	}
}

func buildSubtaskPrompt(mainGoal, subtaskDesc, nextPrompt, userAssist string) string {
	var b strings.Builder
	b.WriteString(subtaskDesc)
	if strings.TrimSpace(mainGoal) != "" && strings.TrimSpace(mainGoal) != strings.TrimSpace(subtaskDesc) {
		b.WriteString("\n\nOVERALL MAIN GOAL: ")
		b.WriteString(mainGoal)
	}
	if strings.TrimSpace(nextPrompt) != "" {
		b.WriteString("\n\nPREVIOUS ATTEMPT FEEDBACK / NEXT STEP: ")
		b.WriteString(nextPrompt)
	}
	if strings.TrimSpace(userAssist) != "" {
		b.WriteString("\n\nHELPER MESSAGE FROM THE USER: ")
		b.WriteString(userAssist)
	}
	return b.String()
}

func buildHistoryContext(prevActionsJSON string, promptLog []PromptLog) string {
	if strings.TrimSpace(prevActionsJSON) != "" {
		return prevActionsJSON
	}
	promptLogBytes, err := json.Marshal(promptLog)
	if err != nil {
		return "[]"
	}
	return string(promptLogBytes)
}

func (e *Engine) captureScreenObservation(ctx context.Context, task *Task, previousOCR string, iteration int64, includeCursorOCR bool) (*ScreenObservation, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	screenshotImg, err := e.session.CaptureScreenshot(ctx)
	if err != nil {
		return nil, err
	}

	colorsDist := imagepkg.DominantColorsToJSONString(imagepkg.DominantColors(screenshotImg, 10))
	grayscale := screenshot.ConvertToGrayscale(screenshotImg)

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	ocrResults := ocr.OCR(grayscale)

	x11WindowsData, x11Err := e.session.WindowsJSON(ctx)
	detectedWindowsJSON := x11WindowsData
	if x11Err != nil {
		log.Printf("Failed to get X11 windows data, falling back to visual window detection: %v", x11Err)
		x11WindowsData = "[]"
		var detectedWindows []string
		for _, ocrElement := range ocrResults {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			ocrElementBB := image.Rect(ocrElement.BoundingBox.XMin, ocrElement.BoundingBox.YMin, ocrElement.BoundingBox.XMax, ocrElement.BoundingBox.YMax)
			windowsJSONString, detectErr := vision.DetectWindow(grayscale, ocrElementBB, ocrElement.Text)
			if detectErr != nil {
				continue
			}
			detectedWindows = append(detectedWindows, windowsJSONString)
		}
		detectedWindowsJSON = "[" + strings.Join(detectedWindows, ",") + "]"
	}

	ocrResultsJSON := ocr.OCRtoJSONString(ocrResults)
	if len(ocrResultsJSON) > 10000 {
		ocrDataMerged := ocr.MergeCloseText(ocrResults, 20, 40)
		ocrResultsJSON = ocr.OCRtoJSONString(ocrDataMerged)
	}

	var textChangesJSON, textChangesSummary string
	if previousOCR != "" {
		textChanges, deltaErr := ocr.GetOCRDelta(previousOCR, ocrResultsJSON)
		if deltaErr != nil {
			log.Printf("Failed to get OCR Delta[iteration: %d]: %v", iteration, deltaErr)
		} else {
			textChangesJSON, deltaErr = ocr.GetOCRDeltaJSONString(textChanges)
			if deltaErr != nil {
				log.Printf("Failed to get OCR Delta JSON string[iteration: %d]: %v", iteration, deltaErr)
			} else {
				// Summarize locally instead of spending an extra LLM round
				// trip on every observation; this halves the number of model
				// calls per iteration.
				textChangesSummary = summarizeOCRDelta(textChanges)
			}
		}
	}

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	boundingBoxesJSON := boundingBoxArrayToJSONString(findBoundingBoxes(screenshotImg))
	cursorPosJSON, _ := e.deps.GetCursorPositionJSON()

	var ocrNearCursor string
	if includeCursorOCR {
		_, cursorY := e.session.CursorPosition()
		rect := image.Rect(0, max(0, cursorY-23), grayscale.Bounds().Max.X, min(cursorY+23, grayscale.Bounds().Max.Y))
		imgUnderCursor := image.NewGray(rect)
		draw.Draw(imgUnderCursor, imgUnderCursor.Bounds(), grayscale, rect.Min, draw.Src)
		ocrNearCursor = ocr.OCRtoJSONString(ocr.OCR(imgUnderCursor))
	}

	return &ScreenObservation{
		Screenshot:         screenshotImg,
		Grayscale:          grayscale,
		ColorsDistribution: colorsDist,
		X11WindowsJSON:     x11WindowsData,
		DetectedWindows:    detectedWindowsJSON,
		OCRResultsJSON:     ocrResultsJSON,
		TextChangesJSON:    textChangesJSON,
		TextChangesSummary: textChangesSummary,
		BoundingBoxesJSON:  boundingBoxesJSON,
		CursorPositionJSON: cursorPosJSON,
		OCRNearCursorJSON:  ocrNearCursor,
	}, nil
}

// summarizeOCRDelta builds a compact description of what changed on screen
// without an extra LLM round trip. The action and verification prompts only
// need to know which texts appeared, disappeared or moved.
func summarizeOCRDelta(delta ocr.Delta) string {
	var b strings.Builder
	writeSection := func(label string, items []ocr.TesseractBoundingBox) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(&b, "%s %d:", label, len(items))
		for i, item := range items {
			if i >= 10 {
				b.WriteString(" ...")
				break
			}
			text := strings.TrimSpace(item.Text)
			if text == "" {
				continue
			}
			fmt.Fprintf(&b, " %q@(%d,%d)", text, item.BoundingBox.XMin, item.BoundingBox.YMin)
		}
		b.WriteString("\n")
	}
	writeSection("added", delta.Added)
	writeSection("removed", delta.Removed)
	writeSection("modified", delta.Modified)
	return strings.TrimSpace(b.String())
}

func (e *Engine) executeSubtaskActions(ctx context.Context, task *Task, subtaskID int, actions []actionpkg.Action, onComplete func()) (ActionBatchResult, error) {
	actionExecutor := actionpkg.DefaultExecutor()
	execCtx := &actionpkg.ExecutionContext{
		Actions:  actions,
		Executor: actionExecutor,
	}

	for i, act := range actions {
		if ctx.Err() != nil {
			return ActionBatchResult{}, ctx.Err()
		}

		e.deps.UpdateAction(task.ID, subtaskID, i, act)

		actionData := actionpkg.ToVerboseMap(act)
		actionData["actionId"] = i
		e.deps.BroadcastUpdate("actionUpdate", map[string]interface{}{
			"taskId":      task.ID,
			"subtaskId":   subtaskID,
			"actionIndex": i,
			"action":      actionData,
		})

		log.Printf("Executing action %d: %s", i, actionpkg.FormatVerbose(act))

		execCtx.Index = i
		res, execErr := actionExecutor.Execute(execCtx, &actions[i])
		if execErr != nil {
			log.Printf("Error executing action %s: %v", actionpkg.FormatVerbose(act), execErr)
		}
		if res.StopIteration {
			if onComplete != nil {
				onComplete()
			}
			return ActionBatchResult{ReportedComplete: true}, nil
		}
	}
	return ActionBatchResult{ReportedComplete: false}, nil
}

// Helper adapters to host capabilities and external packages.
func (e *Engine) breakGoalIntoSubtasks(ctx context.Context, provider, model, thinkingLevel, goal string) ([]SubTask, error) {
	llmSubtasks, err := breakGoalIntoSubtasks(ctx, e.llm, provider, model, thinkingLevel, goal, e.deps.AddTokens)
	if err != nil {
		return nil, err
	}

	subtasks := make([]SubTask, len(llmSubtasks))
	for i, subtask := range llmSubtasks {
		subtasks[i] = SubTask{
			Id:          subtask.Id,
			Description: subtask.Description,
		}
	}
	return subtasks, nil
}

func (e *Engine) replanSubtasks(ctx context.Context, provider, model, thinkingLevel, mainGoal string, completedSubtasks []string, verifierFeedback, ocrJSON, windowsJSON string) ([]SubTask, error) {
	llmSubtasks, err := replanSubtasks(ctx, e.llm, provider, model, thinkingLevel, mainGoal, completedSubtasks, verifierFeedback, ocrJSON, windowsJSON, e.deps.AddTokens)
	if err != nil {
		return nil, err
	}

	subtasks := make([]SubTask, len(llmSubtasks))
	for i, subtask := range llmSubtasks {
		subtasks[i] = SubTask{
			Id:          subtask.Id,
			Description: subtask.Description,
		}
	}
	return subtasks, nil
}

func findBoundingBoxes(img image.Image) []imagepkg.BoundingBox {
	return imagepkg.FindBoundingBoxes(img)
}

func boundingBoxArrayToJSONString(bbArray []imagepkg.BoundingBox) string {
	return imagepkg.BoundingBoxArrayToJSONString(bbArray)
}

func (e *Engine) sendMessageToLLM(ctx context.Context, provider, model, thinkingLevel, artifactsDir, prompt string, bboxes string, ocrContext string, ocrDelta string, prevExecutedCommands string, iteration int64, prevCursorPosJSONString string, allWindowsJSONString string, x11WindowsData string, colorsDistribution string) ([]actionpkg.Action, string, error) {
	cursorPositionJSON, _ := e.deps.GetCursorPositionJSON()
	return sendMessageToLLM(ctx, e.llm, provider, model, thinkingLevel, artifactsDir, prompt, bboxes, ocrContext, ocrDelta, prevExecutedCommands, iteration, prevCursorPosJSONString, allWindowsJSONString, x11WindowsData, colorsDistribution, cursorPositionJSON, e.deps.AddTokens)
}

func (e *Engine) isGoalAchieved(ctx context.Context, provider, model, thinkingLevel, goal string, bboxes string, ocrJSONString string, ocrDelta string, ocrDeltaAbstract string, prevActionsJSONString string, iteration int64, prevCursorPositionJSONString string, allWindowsJSONString string, currentCursorPosition string, ocrDataNearTheCursor string, colorsDistributionBeforeAction string, colorsDistribution string) (bool, string, string) {
	return isGoalAchieved(ctx, e.llm, provider, model, thinkingLevel, goal, bboxes, ocrJSONString, ocrDelta, ocrDeltaAbstract, prevActionsJSONString, iteration, prevCursorPositionJSONString, allWindowsJSONString, currentCursorPosition, ocrDataNearTheCursor, colorsDistributionBeforeAction, colorsDistribution, e.deps.AddTokens)
}

func (e *Engine) isMainGoalAchieved(ctx context.Context, provider, model, thinkingLevel, mainGoal string, completedSubtasks []string, bboxes string, ocrJSONString string, ocrDelta string, ocrDeltaAbstract string, prevActionsJSONString string, iteration int64, prevCursorPositionJSONString string, allWindowsJSONString string, currentCursorPosition string, ocrDataNearTheCursor string, colorsDistributionBeforeAction string, colorsDistribution string) (bool, string, string) {
	return isMainGoalAchieved(ctx, e.llm, provider, model, thinkingLevel, mainGoal, completedSubtasks, bboxes, ocrJSONString, ocrDelta, ocrDeltaAbstract, prevActionsJSONString, iteration, prevCursorPositionJSONString, allWindowsJSONString, currentCursorPosition, ocrDataNearTheCursor, colorsDistributionBeforeAction, colorsDistribution, e.deps.AddTokens)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// actionMaps converts engine actions into the generic action payloads used by
// the host reporting contract.
func actionMaps(actions []actionpkg.Action) []map[string]interface{} {
	maps := make([]map[string]interface{}, len(actions))
	for i, act := range actions {
		maps[i] = actionpkg.ToVerboseMap(act)
	}
	return maps
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
