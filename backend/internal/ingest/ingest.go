package ingest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// Limits from BACKEND.md (Session authentication, Limits).
const (
	MaxClockSkew       = 5 * time.Minute
	maxSessionIDLength = 256
	// MaxSessionAge bounds how long a session id that never got an ended
	// webhook can write events. A lost ended webhook otherwise leaves it open for good.
	MaxSessionAge = 24 * time.Hour
)

var errUnknownSession = errors.New("unknown session")

// invalidField leaves out the value: a URL that fails can still hold a secret.
type invalidField struct {
	field, message string
}

func (e *invalidField) Error() string { return e.field + ": " + e.message }

var skewMessage = fmt.Sprintf("more than %.0f minutes from server time", MaxClockSkew.Minutes())

// checkSession accepts a session from a signed started webhook that has not
// ended and is younger than MaxSessionAge.
func (h *Handler) checkSession(ctx context.Context, sessionID string) error {
	if sessionID == "" || len(sessionID) > maxSessionIDLength {
		return errUnknownSession
	}
	started, live, err := h.store.LiveSession(ctx, sessionID)
	if err != nil {
		h.log.ErrorContext(ctx, "session lookup", slog.String("error", err.Error()))
		return err
	}
	if !live || h.now().Sub(started) > MaxSessionAge {
		return errUnknownSession
	}
	return nil
}

// save redacts before the insert: the audit log is append-only.
func (h *Handler) save(ctx context.Context, sessionID string, e Event) error {
	if h.now().Sub(e.At.Time).Abs() > MaxClockSkew {
		return &invalidField{"at", skewMessage}
	}
	loc, err := Locate(e.URL, h.sensitive)
	if err != nil {
		return &invalidField{"url", err.Error()}
	}
	if e.URL, err = Redact(e.URL); err != nil {
		return &invalidField{"url", err.Error()}
	}
	if e.Form, err = redactForm(e.Form); err != nil {
		return &invalidField{"form.action", err.Error()}
	}
	rec := Record{SessionID: sessionID, OccurredAt: e.At.Time, Location: loc, Payload: e}
	if err := h.store.Insert(ctx, rec); err != nil {
		h.log.ErrorContext(ctx, "insert event", slog.String("error", err.Error()))
		return err
	}
	return nil
}

// redactForm returns a copy, so the caller's form keeps the raw action.
func redactForm(f *Form) (*Form, error) {
	if f == nil || f.Action == nil {
		return f, nil
	}
	action, err := Redact(*f.Action)
	if err != nil {
		return nil, err
	}
	c := *f
	c.Action = &action
	return &c, nil
}
