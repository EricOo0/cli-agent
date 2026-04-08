package domain

import "time"

const (
	// ToolCallStatusStarted 表示工具调用已开始。
	ToolCallStatusStarted = "started"
	// ToolCallStatusCompleted 表示工具调用已完成。
	ToolCallStatusCompleted = "completed"
	// ToolCallStatusFailed 表示工具调用失败。
	ToolCallStatusFailed = "failed"
)

// ToolCall 表示一次工具调用的元数据记录。
type ToolCall struct {
	ID          string
	SessionID   string
	TurnID      string
	ToolName    string
	InputJSON   string
	Status      string
	StartedAt   time.Time
	CompletedAt *time.Time
}

// ToolResult 表示一次工具调用的结果记录。
type ToolResult struct {
	ID           string
	ToolCallID   string
	Status       string
	OutputText   string
	ArtifactPath string
	ErrorText    string
	CreatedAt    time.Time
}
