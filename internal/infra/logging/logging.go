// Package logging configures slog with JSON or tinted text output.
package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/lmittmann/tint"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// Config configures slog output level, format, and color mode.
type Config struct {
	Level string
	JSON  bool
	Color string
}

type contextKey string

const (
	loggerKey          contextKey = "onemoreffmpeg.logger"
	verboseCommandsKey contextKey = "onemoreffmpeg.verbose_commands"
)

func New(w io.Writer, cfg Config) (*slog.Logger, error) {
	level, err := parseLevel(cfg.Level)
	if err != nil {
		return nil, err
	}
	if cfg.JSON {
		return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})), nil
	}
	return slog.New(tint.NewTextHandler(w, &tint.Options{
		Level:   level,
		NoColor: !colorEnabled(w, cfg.Color),
	})), nil
}

func parseLevel(level string) (slog.Level, error) {
	switch level {
	case "error":
		return slog.LevelError, nil
	case "warn":
		return slog.LevelWarn, nil
	case "info", "":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "trace":
		return slog.LevelDebug - 4, nil
	default:
		return slog.LevelInfo, apperrors.New(apperrors.E7005, "invalid log level")
	}
}

func colorEnabled(w io.Writer, mode string) bool {
	switch mode {
	case "always":
		return true
	case "never", "":
		return false
	default:
		if os.Getenv("NO_COLOR") != "" || strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
			return false
		}
		return supportsColor(w)
	}
}

func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey, logger)
}

func FromContext(ctx context.Context) *slog.Logger {
	if ctx == nil {
		return slog.Default()
	}
	if logger, ok := ctx.Value(loggerKey).(*slog.Logger); ok && logger != nil {
		return logger
	}
	return slog.Default()
}

// WithVerboseCommands marks ctx so explicit `--log-level info` promotes
// command/system-probe logs from debug to info, while default/quiet runs stay silent.
func WithVerboseCommands(ctx context.Context, enabled bool) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, verboseCommandsKey, enabled)
}

// LogProbe emits a structured command or system-probe log entry at Info when
// WithVerboseCommands(ctx, true) is active, or Debug otherwise.
func LogProbe(ctx context.Context, msg string, attrs ...any) {
	logger := FromContext(ctx)
	if ctx != nil {
		if infoMode, _ := ctx.Value(verboseCommandsKey).(bool); infoMode {
			logger.Info(msg, attrs...)
			return
		}
	}
	logger.Debug(msg, attrs...)
}
