package task

import "testing"

// A task card always shows the user's prompt: the message that comes with a
// terminal status is the reason or summary and is kept as the task's detail.
func TestUpdateTaskStatusKeepsPromptAndStoresDetail(t *testing.T) {
	task := CreateTask("open the file manager", "", "", "", "session-detail")
	defer func() {
		managerMutex.Lock()
		delete(tasks, task.ID)
		managerMutex.Unlock()
	}()

	UpdateTaskStatus(task.ID, StatusInProgress, "")
	UpdateTaskStatus(task.ID, StatusBroken, "no instance of file manager identified on screen")
	got, ok := GetTask(task.ID)
	if !ok {
		t.Fatal("task missing")
	}
	if got.Message != "open the file manager" {
		t.Fatalf("message = %q, want the user's prompt", got.Message)
	}
	if got.Detail != "no instance of file manager identified on screen" {
		t.Fatalf("detail = %q", got.Detail)
	}

	// A completed status that repeats the prompt adds no detail.
	other := CreateTask("open applications menu", "", "", "", "session-detail")
	defer func() {
		managerMutex.Lock()
		delete(tasks, other.ID)
		managerMutex.Unlock()
	}()
	UpdateTaskStatus(other.ID, StatusCompleted, "open applications menu")
	got, _ = GetTask(other.ID)
	if got.Message != "open applications menu" || got.Detail != "" {
		t.Fatalf("message = %q detail = %q", got.Message, got.Detail)
	}
}
