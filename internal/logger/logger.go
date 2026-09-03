package logger

import (
	"context"
	"fmt"
	"log/slog"
	"os"
)

type FormattedLogger struct {
	*slog.Logger
}

func (l *FormattedLogger) logf(ctx context.Context, level slog.Level, format string, args ...any) {
	if !l.Logger.Enabled(ctx, level) {
		return
	}
	var msg string
	if len(args) > 0 {
		msg = fmt.Sprintf(format, args...)
	} else {
		msg = format
	}
	l.Logger.Log(ctx, level, msg)
}

// Overload to accept format strings directly
func (l *FormattedLogger) Debug(format string, args ...any) {
	l.logf(context.Background(), slog.LevelDebug, format, args...)
}

func (l *FormattedLogger) Info(format string, args ...any) {
	l.logf(context.Background(), slog.LevelInfo, format, args...)
}

func (l *FormattedLogger) Warn(format string, args ...any) {
	l.logf(context.Background(), slog.LevelWarn, format, args...)
}

func (l *FormattedLogger) Error(format string, args ...any) {
	l.logf(context.Background(), slog.LevelError, format, args...)
}

var Log *FormattedLogger

func Init(filePath string) (*os.File, error) {
	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, err
	}
	handler := slog.NewJSONHandler(file, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	})
	Log = &FormattedLogger{Logger: slog.New(handler)}
	return file, nil
}
