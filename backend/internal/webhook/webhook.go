package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

var (
	errBadSignature = errors.New("bad signature")
	errRetryLater   = errors.New("session not known yet")
)

// Errors an EventStore returns, so the handler can choose the answer.
var (
	ErrUnknownSession = errors.New("unknown session")
	ErrInvalidEvent   = errors.New("invalid event")
)

// UnknownSessionRetry is how long after created_at an entry for an unknown
// session gets 503, so Webfuse retries it. A retry of the started webhook can
// arrive after the entries of its session (BACKEND.md, Events from the audit log).
const UnknownSessionRetry = time.Hour

// EventStore stores one client log entry as an audit event. cmd/server
// injects the events recorder.
type EventStore interface {
	Record(ctx context.Context, entry []byte, occurredAt time.Time) error
}

// RecordFunc is an EventStore from a function. go-arch-lint refuses a type of
// another component injected into this slice, so cmd/server passes a function.
type RecordFunc func(ctx context.Context, entry []byte, occurredAt time.Time) error

func (f RecordFunc) Record(ctx context.Context, entry []byte, occurredAt time.Time) error {
	return f(ctx, entry, occurredAt)
}

// accept verifies, parses and stores one delivery. It ignores every category
// except session start and end and client logs. It logs each outcome, a store
// error included. A signed delivery that it cannot use returns nil: Webfuse
// retries every non-2xx, and a retry of the same body cannot succeed
// (BACKEND.md, Webhooks).
func (h *Handler) accept(ctx context.Context, signature string, plain []byte) error {
	if !Verify(h.secret, signature, plain) {
		h.log.WarnContext(ctx, "webhook signature mismatch", slog.Int("header_length", len(signature)))
		return errBadSignature
	}

	var env Envelope
	if err := json.Unmarshal(plain, &env); err != nil {
		h.log.WarnContext(ctx, "webhook dropped: body does not decode", slog.String("error", err.Error()))
		return nil
	}
	log := h.log.With(slog.String("category", env.Category), slog.String("sequence_id", string(env.SequenceID)))
	switch env.Category {
	case CategorySessionStarted, CategorySessionEnded:
		return h.acceptSession(ctx, log, env)
	case CategoryClientLogAdded:
		return h.acceptClientLog(ctx, log, env)
	}
	log.InfoContext(ctx, "webhook ignored")
	return nil
}

func (h *Handler) acceptSession(ctx context.Context, log *slog.Logger, env Envelope) error {
	d, err := env.delivery()
	if err != nil {
		log.WarnContext(ctx, "webhook dropped: incomplete session data", slog.String("error", err.Error()))
		return nil
	}
	applied, err := h.store.Apply(ctx, d)
	if err != nil {
		return fmt.Errorf("store webhook %s %s: %w", env.Category, env.SequenceID, err)
	}
	log.InfoContext(ctx, "webhook accepted", slog.Bool("repeat", !applied))
	return nil
}

// acceptClientLog stores the entry at created_at. The docs do not say if a
// retry keeps created_at. We assume it does (BACKEND.md, Events from the audit log).
func (h *Handler) acceptClientLog(ctx context.Context, log *slog.Logger, env Envelope) error {
	if env.CreatedAt == nil {
		log.WarnContext(ctx, "webhook dropped: no created_at")
		return nil
	}
	err := h.events.Record(ctx, env.Data, env.CreatedAt.Time)
	switch {
	case err == nil:
		log.InfoContext(ctx, "webhook accepted")
		return nil
	case errors.Is(err, ErrUnknownSession) && h.now().Sub(env.CreatedAt.Time) < UnknownSessionRetry:
		log.WarnContext(ctx, "webhook retry: unknown session")
		return errRetryLater
	case errors.Is(err, ErrUnknownSession), errors.Is(err, ErrInvalidEvent):
		log.WarnContext(ctx, "webhook dropped", slog.String("error", err.Error()))
		return nil
	}
	return fmt.Errorf("store client log %s: %w", env.SequenceID, err)
}
