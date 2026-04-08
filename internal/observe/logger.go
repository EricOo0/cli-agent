package observe

import "log/slog"

// NewLogger 创建最小结构化日志实例。
func NewLogger() *slog.Logger {
	return slog.Default()
}
