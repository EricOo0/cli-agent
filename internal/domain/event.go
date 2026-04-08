package domain

import "time"

const (
	// EventTypeTurnStarted 表示 turn 已创建。
	EventTypeTurnStarted = "turn.started"
	// EventTypeModelRequested 表示模型调用已开始。
	EventTypeModelRequested = "model.requested"
	// EventTypeModelCompleted 表示模型调用已完成。
	EventTypeModelCompleted = "model.completed"
	// EventTypeToolStarted 表示工具执行已开始。
	EventTypeToolStarted = "tool.started"
	// EventTypeToolCompleted 表示工具执行已完成。
	EventTypeToolCompleted = "tool.completed"
	// EventTypeTurnCompleted 表示 turn 已完成。
	EventTypeTurnCompleted = "turn.completed"
)

// Event 表示一条可观测运行时事件。
type Event struct {
	ID        string
	SessionID string
	TurnID    string
	Type      string
	Summary   string
	CreatedAt time.Time
}
