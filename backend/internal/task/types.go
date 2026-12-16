package task

import (
	"context"
	"time"
)

// Task represents a running task
type Task struct {
	ID                     string             `json:"id"`
	Status                 string             `json:"status"`           // "in-the-queue", "in-progress", "completed", "broken", "canceled"
	Message                string             `json:"message"`          // the user's prompt; never replaced by a status reason
	Detail                 string             `json:"detail,omitempty"` // terminal status reason/summary (why it broke, what happened)
	Provider               string             `json:"provider,omitempty"`
	Model                  string             `json:"model,omitempty"`
	ThinkingLevel          string             `json:"thinkingLevel,omitempty"`
	ExecutionEngine        string             `json:"executionEngine,omitempty"`
	ExecutionEngineVersion string             `json:"executionEngineVersion,omitempty"`
	SessionID              string             `json:"sessionId,omitempty"`
	CreatedAt              time.Time          `json:"createdAt"`
	Context                context.Context    `json:"-"` // Context for cancellation (not serializable)
	CancelFunc             context.CancelFunc `json:"-"` // Function to cancel the context (not serializable)
}

// TaskUpdate represents a task status update
type TaskUpdate struct {
	Type    string `json:"type"`
	TaskID  string `json:"taskId"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Model   string `json:"model,omitempty"`
}

// ExecutionState represents the current execution engine state
type ExecutionState struct {
	Tasks        []Task                       `json:"tasks"`
	SelectedTask string                       `json:"selectedTask"`
	RunningTask  string                       `json:"runningTask"`
	QueuedTasks  []string                     `json:"queuedTasks"`
	Subtasks     map[string][]SubtaskSnapshot `json:"subtasks"`
}

// SubtaskSnapshot is the serializable live state of a subtask for the execution engine UI.
type SubtaskSnapshot struct {
	ID          int                      `json:"id"`
	Description string                   `json:"description"`
	IsActive    bool                     `json:"isActive"`
	IsCompleted bool                     `json:"isCompleted"`
	Actions     []map[string]interface{} `json:"actions"`
}

// UserAssistMessage represents a user-assist message waiting to be injected
type UserAssistMessage struct {
	TaskID    string    `json:"taskId"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
	Injected  bool      `json:"injected"`
}
