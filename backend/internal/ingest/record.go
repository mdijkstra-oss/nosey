package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// ErrUnknownSession is an entry for a session that no started webhook created yet.
var ErrUnknownSession = errors.New("unknown session")

// InvalidError is an entry that breaks a rule. It leaves out the value: a URL
// that fails can still hold a secret.
type InvalidError struct{ Field, Message string }

func (e *InvalidError) Error() string { return e.Field + ": " + e.Message }

// entryExtras are the keys next to the event: the extension adds session_id,
// Webfuse adds space_id (BACKEND.md, Events from the audit log).
var entryExtras = []string{"session_id", "space_id"}

// entrySchema is the Event schema, so an entry follows the same field rules
// as the wire contract.
var entryRegistry, entrySchema = func() (huma.Registry, *huma.Schema) {
	r := huma.NewMapRegistry("#/components/schemas/", huma.DefaultSchemaNamer)
	return r, r.Schema(reflect.TypeFor[Event](), true, "")
}()

// Record stores one client log entry of the Webfuse audit log. occurredAt is
// the webhook created_at, a Webfuse server time.
func (h *Handler) Record(ctx context.Context, entry []byte, occurredAt time.Time) error {
	sessionID, e, err := decodeEntry(entry)
	if err != nil {
		return err
	}
	started, ok, err := h.store.SessionStart(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("session lookup: %w", err)
	}
	if !ok {
		return ErrUnknownSession
	}
	if occurredAt.Sub(started) > MaxSessionAge {
		return &InvalidError{"session_id", "the session started more than 24 hours before the entry"}
	}
	err = h.insert(ctx, sessionID, occurredAt, h.now(), e)
	var field *invalidField
	if errors.As(err, &field) {
		return &InvalidError{field.field, field.message}
	}
	return err
}

func decodeEntry(entry []byte) (string, Event, error) {
	var raw map[string]any
	if err := json.Unmarshal(entry, &raw); err != nil {
		return "", Event{}, &InvalidError{"entry", "not a JSON object"}
	}
	sessionID, _ := raw["session_id"].(string)
	if sessionID == "" || len(sessionID) > maxSessionIDLength {
		return "", Event{}, &InvalidError{"session_id", "missing, or longer than 256 characters"}
	}
	for _, k := range entryExtras {
		delete(raw, k)
	}
	res := &huma.ValidateResult{}
	huma.Validate(entryRegistry, entrySchema, huma.NewPathBuffer([]byte{}, 0), huma.ModeWriteToServer, raw, res)
	if len(res.Errors) > 0 {
		var d *huma.ErrorDetail
		if errors.As(res.Errors[0], &d) {
			return "", Event{}, &InvalidError{d.Location, d.Message}
		}
		return "", Event{}, &InvalidError{"entry", res.Errors[0].Error()}
	}
	var e Event
	b, err := json.Marshal(raw)
	if err == nil {
		err = json.NewDecoder(bytes.NewReader(b)).Decode(&e)
	}
	if err != nil {
		return "", Event{}, &InvalidError{"entry", err.Error()}
	}
	if err := checkURL(e.URL, false); err != nil {
		return "", Event{}, &InvalidError{"url", err.Error()}
	}
	if f, ok := e.Detail.(FormSubmitted); ok && f.Form.Action != nil {
		if err := checkURL(*f.Form.Action, true); err != nil {
			return "", Event{}, &InvalidError{"form.action", err.Error()}
		}
	}
	return sessionID, e, nil
}
