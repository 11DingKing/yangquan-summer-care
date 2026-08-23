package observability

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

func NewLogger(output io.Writer, level string) *slog.Logger {
	if output == nil {
		output = os.Stdout
	}
	var selected slog.Level
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		selected = slog.LevelDebug
	case "warn":
		selected = slog.LevelWarn
	case "error":
		selected = slog.LevelError
	default:
		selected = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: selected, AddSource: selected == slog.LevelDebug}))
}
