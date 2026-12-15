// Package executionengine defines the contract between the task host and
// pluggable execution engines.
//
// An execution engine owns everything between the user's task message and the
// LLM API: how it gathers and processes screen data, which prompts it sends,
// which action format it negotiates with the model, how it loops, verifies and
// replans, and how it parses responses. The host only provides capabilities
// (LLM access and session/screen access) and enforces task-state and
// statistics reporting.
package executionengine

import (
	"context"
	"image"

	"useless-agent/internal/llm"
)

// Task statuses recognized by the host. Every run must end in one of the
// terminal statuses (completed, broken, canceled); the host enforces this
// even if an engine returns without reporting.
const (
	StatusQueued     = "in-the-queue"
	StatusInProgress = "in-progress"
	StatusCompleted  = "completed"
	StatusBroken     = "broken"
	StatusCanceled   = "canceled"
)

// Task is the engine-agnostic description of a unit of work. It carries the
// main task text plus the LLM selection the user made in the chat section.
type Task struct {
	ID            string
	Message       string
	Provider      string
	Model         string
	ThinkingLevel string
	SessionID     string
	Context       context.Context
	CancelFunc    context.CancelFunc
}

// Info identifies and describes an engine implementation.
type Info struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
	IsDefault   bool   `json:"isDefault"`
}

// Key returns the canonical "name/version" registry key.
func (i Info) Key() string {
	return normalizeName(i.Name) + "/" + normalizeVersion(i.Version)
}

// Engine is a pluggable execution engine. Implementations own their prompts,
// observation processing, action format, loops and verification.
type Engine interface {
	// Info returns the engine identity shown in the UI and used for lookup.
	Info() Info

	// Run executes the task. Progress, terminal task state and statistics are
	// reported through deps.Reporter. A returned error is treated as a broken
	// task by the host unless a terminal status was already reported.
	Run(ctx context.Context, task *Task, deps *Dependencies) error
}

// OptionalLLM is implemented by engines that can run without any LLM
// credentials (they resolve requests locally and use a model only as an
// optional fallback). The host skips its credential check for them.
type OptionalLLM interface {
	LLMOptional() bool
}

// Reporter is the enforced reporting contract. Engines report task state and
// statistics through it; they never touch the task manager or websocket layer
// directly.
type Reporter interface {
	// UpdateTaskStatus reports a task status transition. Terminal statuses are
	// completed, broken and canceled.
	UpdateTaskStatus(taskID, status, message string)

	// UpdateSubtask reports a subtask and its current action payloads.
	UpdateSubtask(taskID string, subtaskID int, description string, isActive bool, actions []map[string]interface{})

	// UpdateAction reports a single action payload for the live UI.
	UpdateAction(taskID string, subtaskID int, actionIndex int, action map[string]interface{})

	// Emit broadcasts an engine-defined progress event (for example
	// "actionUpdate", "subtaskUpdate" or "completionEvent").
	Emit(updateType string, data interface{})

	// AddTokens reports token usage statistics.
	AddTokens(tokens int)

	// User-assist messages injected by the user while the task is running.
	GetUserAssist(taskID string) (message string, ok bool)
	CleanupUserAssist(taskID string)
}

// LLM provides access to the configured LLM providers.
type LLM interface {
	// Client returns a chat client and the resolved model ID for the requested
	// provider/model. Empty provider/model falls back to the configured default.
	Client(provider, model string) (llm.Client, string, error)
}

// Session provides read access to the session (server) screen and artifacts.
type Session interface {
	// CaptureScreenshot returns the current screen image.
	CaptureScreenshot(ctx context.Context) (image.Image, error)

	// CursorPosition returns the current cursor position.
	CursorPosition() (x, y int)
	CursorPositionJSON() (string, error)

	// WindowsJSON returns the session window list as JSON.
	WindowsJSON(ctx context.Context) (string, error)

	// PrepareArtifactsDir returns (and creates) the artifact directory for a task.
	PrepareArtifactsDir(taskID string) (string, error)
}

// Dependencies are the capabilities injected by the host into every engine.
type Dependencies struct {
	LLM      LLM
	Session  Session
	Reporter Reporter
}
