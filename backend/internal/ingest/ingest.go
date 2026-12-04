package ingest

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Limits from BACKEND.md (Session authentication, Limits).
const (
	maxSessionIDLength = 256
	// MaxSessionAge bounds how long a session id can write events, ended or
	// not. A lost ended webhook otherwise leaves it open for good.
	MaxSessionAge = 24 * time.Hour
	// maxClockStepBack lets an NTP correction between capture and send pass.
	maxClockStepBack = time.Minute
)

var errUnknownSession = errors.New("unknown session")

// invalidField leaves out the value: a URL that fails can still hold a secret.
type invalidField struct {
	field, message string
}

func (e *invalidField) Error() string { return e.field + ": " + e.message }

// checkSession accepts a session from a signed started webhook that is
// younger than MaxSessionAge. An ended session still takes the events that
// the extension queued before the end (BACKEND.md, Event time).
func (h *Handler) checkSession(ctx context.Context, sessionID string) (Session, error) {
	if sessionID == "" || len(sessionID) > maxSessionIDLength {
		return Session{}, errUnknownSession
	}
	s, ok, err := h.store.Session(ctx, sessionID)
	if err != nil {
		return Session{}, fmt.Errorf("session lookup: %w", err)
	}
	if !ok || h.now().Sub(s.StartedAt) > MaxSessionAge {
		return Session{}, errUnknownSession
	}
	return s, nil
}

// occurredAt puts the event on the server clock. It uses only the gap between
// the two extension times, so a wrong extension clock and time in the queue
// do not move the event (BACKEND.md, Event time).
func occurredAt(at, sentAt, received time.Time, s Session) (time.Time, error) {
	age := sentAt.Sub(at)
	if age < -maxClockStepBack || age > MaxSessionAge {
		return time.Time{}, &invalidField{"X-Sent-At", "must be at most 1 minute before at, and at most 24 hours after it"}
	}
	age = max(age, 0)
	t := received.Add(-age)
	if t.Before(s.StartedAt) {
		t = s.StartedAt
	}
	if s.EndedAt != nil && t.After(*s.EndedAt) {
		t = *s.EndedAt
	}
	return t, nil
}

func (h *Handler) save(ctx context.Context, s Session, sentAt time.Time, e Event) error {
	received := h.now()
	occurred, err := occurredAt(e.At.Time, sentAt, received, s)
	if err != nil {
		return err
	}
	return h.insert(ctx, s.ID, occurred, received, e)
}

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
