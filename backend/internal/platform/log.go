package platform

import (
	"io"
	"log/slog"
)

// NewLogger returns the JSON logger every part of the backend uses.
func NewLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo}))
}
