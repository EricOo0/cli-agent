package runtime

import "strings"

const (
	ChatRoleUser      = "user"
	ChatRoleAssistant = "assistant"
)

// ChatMessage 表示运行时层使用的标准化消息结构。
// Role 目前只支持 user 和 assistant。
type ChatMessage struct {
	Role    string
	Content string
}

// ChatTurnRequest 描述一次对话回合的输入。
// SessionID 为空时表示需要创建新 session。
type ChatTurnRequest struct {
	SessionID string
	UserInput string
}

// ChatTurnResult 描述一次对话回合执行后的结果。
// 返回值同时携带 session / turn 标识，方便后续恢复、追踪和观测。
type ChatTurnResult struct {
	SessionID     string
	TurnID        string
	TurnIndex     int
	AssistantText string
}

// NormalizedInput 返回去除首尾空白后的用户输入。
func (r ChatTurnRequest) NormalizedInput() string {
	return strings.TrimSpace(r.UserInput)
}
