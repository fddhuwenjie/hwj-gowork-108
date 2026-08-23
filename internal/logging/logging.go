// Package logging 提供基于 log/slog 的结构化 JSON 日志。
package logging

import (
	"io"
	"log/slog"
	"strings"
)

// New 创建 JSON 结构化日志器。level 支持 debug/info/warn/error。
func New(level string, w io.Writer) *slog.Logger {
	var lv slog.Level
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		lv = slog.LevelDebug
	case "warn", "warning":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lv})
	return slog.New(h)
}

// With 返回带请求上下文字段的日志器。
func With(l *slog.Logger, kv ...any) *slog.Logger {
	if len(kv) == 0 {
		return l
	}
	return l.With(kv...)
}
