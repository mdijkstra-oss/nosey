package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/events"
	"github.com/mdijkstra-oss/nosey/backend/internal/webhook"
)

// recordEvents gives the webhook slice the event rules. Slices do not import
// each other, so the error mapping lives here (AGENTS.md, Backend structure).
func recordEvents(recorder *events.Recorder) webhook.RecordFunc {
	return func(ctx context.Context, entry []byte, occurredAt time.Time) error {
		err := recorder.Record(ctx, entry, occurredAt)
		var invalid *events.InvalidError
		switch {
		case errors.Is(err, events.ErrUnknownSession):
			return webhook.ErrUnknownSession
		case errors.As(err, &invalid):
			return fmt.Errorf("%w: %w", webhook.ErrInvalidEvent, err)
		}
		return err
	}
}
