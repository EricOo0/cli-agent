package domain

import "time"

const (
	// MessageRoleUser 表示用户消息。
	MessageRoleUser = "user"
	// MessageRoleAssistant 表示助手消息。
	MessageRoleAssistant = "assistant"
	// MessageRoleTool 表示工具消息。
	MessageRoleTool = "tool"
)

// Message 表示 transcript 中的一条文本消息。
// Phase 3 先只记录 user / assistant 文本内容，后续可扩展更多消息类型。
type Message struct {
	ID        string
	SessionID string
	TurnID    string
	Role      string
	Content   string
	CreatedAt time.Time
}
