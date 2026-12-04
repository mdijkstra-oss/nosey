package ingest

import (
	"context"
	"fmt"
	"time"
)

// Limits from BACKEND.md (Events from the audit log).
const (
	maxSessionIDLength = 256
	// MaxSessionAge bounds how long after its start a session takes entries.
	// A lost ended webhook otherwise leaves it open for good.
	MaxSessionAge = 24 * time.Hour
)

// invalidField leaves out the value: a URL that fails can still hold a secret.
type invalidField struct {
	field, message string
}

func (e *invalidField) Error() string { return e.field + ": " + e.message }

// insert redacts before the insert: the audit log is append-only.
func (h *Handler) insert(ctx context.Context, sessionID string, occurred, received time.Time, e Event) error {
	loc, err := Locate(e.URL, h.sensitive)
	if err != nil {
		return &invalidField{"url", err.Error()}
	}
	if e.URL, err = Redact(e.URL); err != nil {
		return &invalidField{"url", err.Error()}
	}
	if f, ok := e.Detail.(FormSubmitted); ok && f.Form.Action != nil {
		action, err := Redact(*f.Form.Action)
		if err != nil {
			return &invalidField{"form.action", err.Error()}
		}
		f.Form.Action = &action
		e.Detail = f
	}
	rec := Record{SessionID: sessionID, OccurredAt: occurred, ReceivedAt: received, Location: loc, Payload: e}
	if err := h.store.Insert(ctx, rec); err != nil {
		return fmt.Errorf("insert event: %w", err)
	}
	return nil
}
