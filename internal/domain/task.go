package domain

import "time"

const (
	// TaskStatusOpen 表示任务尚未开始。
	TaskStatusOpen = "open"
	// TaskStatusRunning 表示任务正在执行。
	TaskStatusRunning = "running"
	// TaskStatusBlocked 表示任务被阻塞。
	TaskStatusBlocked = "blocked"
	// TaskStatusDone 表示任务已完成。
	TaskStatusDone = "done"
)

// Task 表示 session 级别的待办任务。
// Phase 4 先由 todo_write 工具统一覆盖写入，后续可扩展更细粒度更新能力。
type Task struct {
	ID        string
	SessionID string
	Title     string
	Status    string
	Position  int
	CreatedAt time.Time
	UpdatedAt time.Time
}
