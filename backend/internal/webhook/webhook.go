package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
)

var errBadSignature = errors.New("bad signature")

// accept verifies, parses and stores one delivery. It ignores every category
// except session start and end. It logs each outcome, a store error included.
// A signed delivery that it cannot use returns nil: Webfuse retries every
// non-2xx, and a retry of the same body cannot succeed (BACKEND.md, Webhook).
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
	if env.Category != CategorySessionStarted && env.Category != CategorySessionEnded {
		log.InfoContext(ctx, "webhook ignored")
		return nil
	}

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
