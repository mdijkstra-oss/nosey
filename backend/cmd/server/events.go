package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
	"github.com/mdijkstra-oss/nosey/backend/internal/webhook"
)

// recordEvents gives the webhook slice the ingest rules. Slices do not import
// each other, so the error mapping lives here (AGENTS.md, Backend structure).
func recordEvents(ingestSlice *ingest.Handler) webhook.RecordFunc {
	return func(ctx context.Context, entry []byte, occurredAt time.Time) error {
		err := ingestSlice.Record(ctx, entry, occurredAt)
		var invalid *ingest.InvalidError
		switch {
		case errors.Is(err, ingest.ErrUnknownSession):
			return webhook.ErrUnknownSession
		case errors.As(err, &invalid):
			return fmt.Errorf("%w: %w", webhook.ErrInvalidEvent, err)
		}
		return err
	}
}
