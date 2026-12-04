// Package events holds the rules for key events: the schema, the URL checks,
// redaction and the insert. The webhook slice gives it each client log entry
// (BACKEND.md, Events from the audit log).
package events

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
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

// Config sets the event rules. A zero Now means time.Now.
type Config struct {
	SensitivePaths []string
	Now            func() time.Time
}

// Recorder stores client log entries as audit events.
type Recorder struct {
	store     Store
	sensitive []string
	now       func() time.Time
}

// New stores events on the app role pool.
func New(pool *pgxpool.Pool, cfg Config) (*Recorder, error) {
	return newRecorder(&pgStore{pool: pool}, cfg)
}

func newRecorder(store Store, cfg Config) (*Recorder, error) {
	sensitive := SensitivePrefixes(cfg.SensitivePaths)
	if len(sensitive) == 0 {
		return nil, errors.New("BACKEND_SENSITIVE_PATHS holds no path")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Recorder{store: store, sensitive: sensitive, now: cfg.Now}, nil
}

// EventSchemaName is the name of the key event in the OpenAPI document.
const EventSchemaName = "events.Event"

// Register puts the event schema in the OpenAPI document, so the extension
// takes its KeyEvent type from the Go types (ARCHITECTURE.md, Wire contract).
// Huma leaves out a schema that nothing refers to, so a webhooks item refers
// to it. It is the entry that Webfuse sends in client_log_added.
func (r *Recorder) Register(api huma.API) {
	doc := api.OpenAPI()
	reg := doc.Components.Schemas
	reg.Map()[EventSchemaName] = reg.Schema(reflect.TypeFor[Event](), true, "")
	if doc.Webhooks == nil {
		doc.Webhooks = map[string]*huma.PathItem{}
	}
	doc.Webhooks["client_log_entry"] = &huma.PathItem{Post: &huma.Operation{
		OperationID: "client-log-entry",
		Summary:     "A key event in the data of a client_log_added webhook. The entry also holds session_id and space_id.",
		RequestBody: &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{
			"application/json": {Schema: &huma.Schema{Ref: "#/components/schemas/" + EventSchemaName}},
		}},
		Responses: map[string]*huma.Response{"200": {Description: "Stored, or dropped with a warning."}},
	}}
}

// Record stores one client log entry of the Webfuse audit log. occurredAt is
// the webhook created_at, a Webfuse server time.
func (r *Recorder) Record(ctx context.Context, entry []byte, occurredAt time.Time) error {
	sessionID, e, err := decodeEntry(entry)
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
	rec, err := r.redact(sessionID, occurredAt, e)
	if err != nil {
		return err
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
	return r, r.Schema(reflect.TypeFor[Event](), true, "")
}()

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

// redact runs before the insert: the audit log is append-only.
func (r *Recorder) redact(sessionID string, occurred time.Time, e Event) (Record, error) {
	loc, err := Locate(e.URL, r.sensitive)
	if err != nil {
		return Record{}, &InvalidError{"url", err.Error()}
	}
	if e.URL, err = Redact(e.URL); err != nil {
		return Record{}, &InvalidError{"url", err.Error()}
	}
	if f, ok := e.Detail.(FormSubmitted); ok && f.Form.Action != nil {
		action, err := Redact(*f.Form.Action)
		if err != nil {
			return Record{}, &InvalidError{"form.action", err.Error()}
		}
		f.Form.Action = &action
		e.Detail = f
	}
	return Record{SessionID: sessionID, OccurredAt: occurred, ReceivedAt: r.now(), Location: loc, Payload: e}, nil
}
