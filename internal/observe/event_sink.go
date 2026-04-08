package observe

import (
	"context"

	"github.com/bytedance/cli-agent/internal/store"
)

// EventSink 为运行时提供统一的事件写入入口。
type EventSink struct {
	repo *store.EventRepo
}

// NewEventSink 创建事件写入器。
func NewEventSink(repo *store.EventRepo) *EventSink {
	return &EventSink{repo: repo}
}

// Record 写入一条事件；当 sink 未启用时安全空转。
func (s *EventSink) Record(ctx context.Context, params store.CreateEventParams) {
	if s == nil || s.repo == nil {
		return
	}
	_, _ = s.repo.Create(ctx, params)
}
