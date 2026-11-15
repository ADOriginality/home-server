// Package logging sets up structured logs written to data/logs on the drive
// and mirrored to the console.
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// maxLogBytes caps driveflix.log before it is rotated to driveflix.log.1 at
// startup, so a long-lived drive never fills up with logs.
const maxLogBytes = 10 << 20

// Setup opens data/logs/driveflix.log (JSON lines) and returns a logger that
// also writes readable text to console. The returned closer flushes the file.
func Setup(logDir, level string, console io.Writer) (*slog.Logger, io.Closer, error) {
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return nil, nil, fmt.Errorf("create log dir: %w", err)
	}
	file := filepath.Join(logDir, "driveflix.log")
	if fi, err := os.Stat(file); err == nil && fi.Size() > maxLogBytes {
		_ = os.Rename(file, file+".1")
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file: %w", err)
	}
	lvl := ParseLevel(level)
	handlers := []slog.Handler{slog.NewJSONHandler(f, &slog.HandlerOptions{Level: lvl})}
	if console != nil {
		handlers = append(handlers, slog.NewTextHandler(console, &slog.HandlerOptions{Level: lvl}))
	}
	return slog.New(slog.NewMultiHandler(handlers...)), f, nil
}

// ParseLevel maps a config string to a slog level, defaulting to info.
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
