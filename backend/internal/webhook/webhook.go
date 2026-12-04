package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
)

var (
	errBadSignature = errors.New("bad signature")
	errNotJSON      = errors.New("body is not JSON")
)

// incompleteError is a session delivery without the fields a session row needs.
type incompleteError struct{ error }

// accept verifies, parses and stores one delivery. It ignores every category
// except session start and end. It logs each outcome, a store error included.
func (h *Handler) accept(ctx context.Context, signature string, plain []byte) error {
	if !Verify(h.secret, signature, plain) {
		h.log.WarnContext(ctx, "webhook signature mismatch", slog.Int("header_length", len(signature)))
		return errBadSignature
	}

	var env Envelope
	if err := json.Unmarshal(plain, &env); err != nil {
		return errNotJSON
	}
	log := h.log.With(slog.String("category", env.Category), slog.String("sequence_id", string(env.SequenceID)))
	if env.Category != CategorySessionStarted && env.Category != CategorySessionEnded {
		log.InfoContext(ctx, "webhook ignored")
		return nil
	}

	d, err := env.delivery()
	if err != nil {
		log.WarnContext(ctx, "webhook incomplete", slog.String("error", err.Error()))
		return incompleteError{err}
	}
	applied, err := h.store.Apply(ctx, d)
	if err != nil {
		log.ErrorContext(ctx, "webhook store", slog.String("error", err.Error()))
		return err
	}
	log.InfoContext(ctx, "webhook accepted", slog.Bool("repeat", !applied))
	return nil
}
