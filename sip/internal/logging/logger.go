package logging

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

// ParseLevel 把配置字符串映射为 slog.Level，未知值回落 info。
func ParseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// New 创建带 module 属性的 JSON logger。
func New(level, module string, w io.Writer) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: ParseLevel(level)})
	l := slog.New(h)
	if module != "" {
		l = l.With("module", module)
	}
	return l
}

// Default 默认输出到 stdout 的 logger。
func Default(level string) *slog.Logger { return New(level, "app", os.Stdout) }
