// Package events holds the rules for key events: the schema, the URL checks,
// redaction and the insert. The webhook slice gives it each client log entry
// (BACKEND.md, Events from the audit log).
package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mdijkstra-oss/nosey/backend/internal/event"
)

const (
	maxSessionIDLength = 256
	// MaxSessionAge bounds how long after its start a session takes entries.
	// A lost ended webhook otherwise leaves it open for good.
	MaxSessionAge = 24 * time.Hour
)

// ErrUnknownSession is an entry for a session that no started webhook created yet.
var ErrUnknownSession = errors.New("unknown session")

// InvalidError is an entry that breaks a rule. It leaves out the value: a URL
// that fails can still hold a secret.
type InvalidError struct{ Field, Message string }

func (e *InvalidError) Error() string { return e.Field + ": " + e.Message }

// Recorder stores client log entries as audit events.
type Recorder struct {
	store     Store
	sensitive []string
}

// New stores events on the app role pool. sensitivePaths is BACKEND_SENSITIVE_PATHS.
func New(pool *pgxpool.Pool, sensitivePaths []string) (*Recorder, error) {
	return newRecorder(&pgStore{pool: pool}, sensitivePaths)
}

func newRecorder(store Store, sensitivePaths []string) (*Recorder, error) {
	sensitive := SensitiveSegments(sensitivePaths)
	if len(sensitive) == 0 {
		return nil, errors.New("BACKEND_SENSITIVE_PATHS holds no path")
	}
	return &Recorder{store: store, sensitive: sensitive}, nil
}

// Record stores one client log entry of the Webfuse audit log. occurredAt is
// the webhook created_at, a Webfuse server time.
func (r *Recorder) Record(ctx context.Context, entry []byte, occurredAt time.Time) error {
	sessionID, e, err := decodeEntry(entry)
	if err != nil {
		return err
	}
	rec, err := r.redact(sessionID, occurredAt, e)
	if err != nil {
		return err
	}
	started, ok, err := r.store.SessionStart(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("session lookup: %w", err)
	}
	if !ok {
		return ErrUnknownSession
	}
	if occurredAt.Sub(started) > MaxSessionAge {
		return &InvalidError{"session_id", "the session started more than 24 hours before the entry"}
	}
	if err := r.store.Insert(ctx, rec); err != nil {
		return fmt.Errorf("insert event: %w", err)
	}
	return nil
}

// entryExtras are the keys next to the event: the extension adds session_id,
// Webfuse adds space_id (BACKEND.md, Events from the audit log).
var entryExtras = []string{"session_id", "space_id"}

// entrySchema is the Event schema, so an entry follows the field rules of the
// wire contract.
var entryRegistry, entrySchema = func() (huma.Registry, *huma.Schema) {
	r := huma.NewMapRegistry("#/components/schemas/", huma.DefaultSchemaNamer)
	return r, r.Schema(reflect.TypeFor[event.Event](), true, "")
}()

func decodeEntry(entry []byte) (string, event.Event, error) {
	var raw map[string]any
	if err := json.Unmarshal(entry, &raw); err != nil {
		return "", event.Event{}, &InvalidError{"entry", "not a JSON object"}
	}
	sessionID, _ := raw["session_id"].(string)
	if sessionID == "" || len(sessionID) > maxSessionIDLength {
		return "", event.Event{}, &InvalidError{"session_id", "missing, or longer than 256 characters"}
	}
	for _, k := range entryExtras {
		delete(raw, k)
	}
	res := &huma.ValidateResult{}
	huma.Validate(entryRegistry, entrySchema, huma.NewPathBuffer([]byte{}, 0), huma.ModeWriteToServer, raw, res)
	if len(res.Errors) > 0 {
		var d *huma.ErrorDetail
		if errors.As(res.Errors[0], &d) {
			return "", event.Event{}, &InvalidError{d.Location, d.Message}
		}
		return "", event.Event{}, &InvalidError{"entry", res.Errors[0].Error()}
	}
	// The decoder skips the extra keys.
	var e event.Event
	if err := json.Unmarshal(entry, &e); err != nil {
		return "", event.Event{}, &InvalidError{"entry", err.Error()}
	}
	return sessionID, e, nil
}

// redact checks the URLs and cuts them. It runs before the insert: the audit
// log is append-only.
func (r *Recorder) redact(sessionID string, occurred time.Time, e event.Event) (Record, error) {
	u, err := parseURL(e.URL, false)
	if err != nil {
		return Record{}, &InvalidError{"url", err.Error()}
	}
	e.URL = Redact(u)
	if f, ok := e.Detail.(event.FormSubmitted); ok && f.Form.Action != nil {
		a, err := parseURL(*f.Form.Action, true)
		if err != nil {
			return Record{}, &InvalidError{"form.action", err.Error()}
		}
		action := Redact(a)
		f.Form.Action = &action
		e.Detail = f
	}
	return Record{SessionID: sessionID, OccurredAt: occurred, Location: Locate(u, r.sensitive), Payload: e}, nil
}
