package tools

import (
	"context"
	"fmt"
	"strings"
)

// PermissionLevel 描述工具的权限级别。
type PermissionLevel int

const (
	// PermissionAuto 表示工具自动执行，不需要用户确认。
	PermissionAuto PermissionLevel = iota
	// PermissionConfirm 表示工具执行前需要用户确认。
	PermissionConfirm
)

// ApprovalRequest 描述一次需要用户确认的工具调用。
type ApprovalRequest struct {
	ToolName string // 工具名称
	ArgsJSON string // 原始参数 JSON
	Editable bool   // 是否允许用户编辑参数（仅 shell）
}

// ApprovalResult 描述用户的确认结果。
type ApprovalResult struct {
	Approved   bool   // 用户是否批准执行
	EditedArgs string // 用户编辑后的参数 JSON，未编辑则为空
}

// ApprovalHandler 由 CLI 层实现，Registry 在需要确认时回调。
// 返回用户的确认结果；handler 为 nil 时所有工具降级为 auto。
type ApprovalHandler func(ctx context.Context, req ApprovalRequest) (ApprovalResult, error)

type executionContextKey struct{}
type eventHandlerKey struct{}
type transcriptHandlerKey struct{}

// ExecutionContext 描述一次工具执行时可用的运行时上下文。
type ExecutionContext struct {
	SessionID string
	TurnID    string
}

const (
	// ToolEventStarted 表示工具开始执行。
	ToolEventStarted = "started"
	// ToolEventCompleted 表示工具执行完成。
	ToolEventCompleted = "completed"
	// ToolEventFailed 表示工具执行失败。
	ToolEventFailed = "failed"
)

// ToolEvent 描述一次工具执行过程中可展示的事件。
type ToolEvent struct {
	Type    string
	Tool    string
	Summary string
	Output  string // 工具执行的输出内容
	Error   string
}

// TranscriptEvent 描述 tool loop 中产生的中间消息事件。
type TranscriptEvent struct {
	Role    string
	Content string
}

// WithExecutionContext 将工具执行上下文写入 context。
func WithExecutionContext(ctx context.Context, execCtx ExecutionContext) context.Context {
	return context.WithValue(ctx, executionContextKey{}, execCtx)
}

// ExecutionContextFromContext 从 context 中提取工具执行上下文。
func ExecutionContextFromContext(ctx context.Context) (ExecutionContext, bool) {
	value := ctx.Value(executionContextKey{})
	if value == nil {
		return ExecutionContext{}, false
	}

	execCtx, ok := value.(ExecutionContext)
	return execCtx, ok
}

// ToolEventHandler 处理工具执行事件。
type ToolEventHandler func(event ToolEvent)

// WithToolEventHandler 将工具事件处理器写入 context。
func WithToolEventHandler(ctx context.Context, handler ToolEventHandler) context.Context {
	return context.WithValue(ctx, eventHandlerKey{}, handler)
}

// EmitToolEvent 向当前上下文中的事件处理器发送工具事件。
func EmitToolEvent(ctx context.Context, event ToolEvent) {
	value := ctx.Value(eventHandlerKey{})
	if value == nil {
		return
	}

	handler, ok := value.(ToolEventHandler)
	if !ok || handler == nil {
		return
	}

	handler(event)
}

// TranscriptEventHandler 处理执行过程中的中间消息事件。
type TranscriptEventHandler func(event TranscriptEvent)

// WithTranscriptEventHandler 将 transcript 事件处理器写入 context。
func WithTranscriptEventHandler(ctx context.Context, handler TranscriptEventHandler) context.Context {
	if handler == nil {
		return ctx
	}

	if value := ctx.Value(transcriptHandlerKey{}); value != nil {
		if existing, ok := value.(TranscriptEventHandler); ok && existing != nil {
			return context.WithValue(ctx, transcriptHandlerKey{}, TranscriptEventHandler(func(event TranscriptEvent) {
				existing(event)
				handler(event)
			}))
		}
	}

	return context.WithValue(ctx, transcriptHandlerKey{}, handler)
}

// EmitTranscriptEvent 向当前上下文中的 transcript 处理器发送事件。
func EmitTranscriptEvent(ctx context.Context, event TranscriptEvent) {
	value := ctx.Value(transcriptHandlerKey{})
	if value == nil {
		return
	}

	handler, ok := value.(TranscriptEventHandler)
	if !ok || handler == nil {
		return
	}

	handler(event)
}

func summarizeToolCall(toolName string, argsJSON string) string {
	argsJSON = strings.TrimSpace(argsJSON)
	if argsJSON == "" {
		return toolName
	}

	const maxLen = 120
	if len(argsJSON) > maxLen {
		argsJSON = argsJSON[:maxLen] + "..."
	}

	return fmt.Sprintf("%s %s", toolName, argsJSON)
}
