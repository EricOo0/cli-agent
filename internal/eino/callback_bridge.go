package eino

import (
	"context"

	"github.com/bytedance/cli-agent/internal/domain"
	"github.com/bytedance/cli-agent/internal/observe"
	"github.com/bytedance/cli-agent/internal/store"
)

// CallbackBridge 为后续工具执行事件预留统一落库入口。
// Phase 3 先提供安全占位实现，当前没有真实工具接入时不会影响主流程。
type CallbackBridge struct {
	tools  *store.ToolRepo
	events *observe.EventSink
}

// NewCallbackBridge 创建工具事件桥接器。
func NewCallbackBridge(tools *store.ToolRepo, events *observe.EventSink) *CallbackBridge {
	return &CallbackBridge{tools: tools, events: events}
}

// RecordToolStart 记录一次工具调用开始。
// 当仓储未启用时，该方法安全空转。
func (b *CallbackBridge) RecordToolStart(ctx context.Context, params store.CreateToolCallParams) (domain.ToolCall, error) {
	if b == nil || b.tools == nil {
		return domain.ToolCall{}, nil
	}

	call, err := b.tools.CreateCall(ctx, params)
	if err != nil {
		return domain.ToolCall{}, err
	}
	if b.events != nil {
		b.events.Record(ctx, store.CreateEventParams{
			SessionID: params.SessionID,
			TurnID:    params.TurnID,
			Type:      domain.EventTypeToolStarted,
			Summary:   params.ToolName,
		})
	}

	return call, nil
}

// RecordToolResult 记录一次工具调用结果，并同步更新调用状态。
// 当仓储未启用时，该方法安全空转。
func (b *CallbackBridge) RecordToolResult(ctx context.Context, callID string, params store.CreateToolResultParams) (domain.ToolResult, error) {
	if b == nil || b.tools == nil {
		return domain.ToolResult{}, nil
	}

	result, err := b.tools.CreateResult(ctx, params)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if err := b.tools.CompleteCall(ctx, callID, params.Status); err != nil {
		return domain.ToolResult{}, err
	}
	if b.events != nil {
		b.events.Record(ctx, store.CreateEventParams{
			SessionID: params.SessionID,
			TurnID:    params.TurnID,
			Type:      domain.EventTypeToolCompleted,
			Summary:   params.ToolName + " " + params.Status,
		})
	}

	return result, nil
}
