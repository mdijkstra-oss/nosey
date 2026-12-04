// Package event holds the shape of an event, once: the key event that the
// extension logs, and the audit event that the dashboard reads
// (ARCHITECTURE.md, Wire contract). Huma builds openapi.json from these types.
package event

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

// Kind is the type of a key event (ARCHITECTURE.md, Events).
type Kind string

const (
	KindNavigation    Kind = "navigation"
	KindFormSubmitted Kind = "form_submitted"
)

// MaxSessionAge is how long after its start a session takes entries. A lost
// ended webhook otherwise leaves it open for good. After it, a session
// without an end is stale for the dashboard.
const MaxSessionAge = 24 * time.Hour

// Kinds lists every kind. SQL cannot share a Go type, so the CHECK on
// audit_events.kind repeats them (TestEveryKindEnumMatchesTheDatabaseCheck).
var Kinds = []Kind{KindNavigation, KindFormSubmitted}

// Detail holds the fields of one kind. Each kind has its own type.
type Detail interface{ EventKind() Kind }

type Navigation struct{}

type FormSubmitted struct {
	Form Form `json:"form"`
}

func (Navigation) EventKind() Kind    { return KindNavigation }
func (FormSubmitted) EventKind() Kind { return KindFormSubmitted }

// Form describes a submitted form. It never holds field values.
// Pointers keep "absent" apart from "empty", so a body round-trips unchanged.
type Form struct {
	ID         *string `json:"id,omitempty" maxLength:"256"`
	Name       *string `json:"name,omitempty" maxLength:"256"`
	Action     *string `json:"action,omitempty" maxLength:"2048"`
	Method     string  `json:"method" enum:"get,post,dialog"`
	FieldCount int     `json:"field_count" minimum:"0" maximum:"500"`
}

// Base holds the fields every key event has.
type Base struct {
	ID  string             `json:"id" format:"uuid"`
	At  wiretime.Timestamp `json:"at"`
	URL string             `json:"url" maxLength:"2048"`
}

// AuditBase holds the fields every audit event has. Each clock has one job.
// OccurredAt is the Webfuse time of the log entry: the lists, the filters and
// the backend rules use it. At is the browser time: it gives the order and
// the pace in the replay of one session, and nothing else. A slow network or
// a retry moves OccurredAt, not At. A wrong participant clock moves At.
type AuditBase struct {
	ID          string             `json:"id"`
	SessionID   string             `json:"session_id"`
	OccurredAt  wiretime.Timestamp `json:"occurred_at"`
	ReceivedAt  wiretime.Timestamp `json:"received_at"`
	At          wiretime.Timestamp `json:"at"`
	URL         string             `json:"url"`
	Host        string             `json:"host"`
	Path        string             `json:"path"`
	PathPattern string             `json:"path_pattern"`
	IsSensitive bool               `json:"is_sensitive"`
	// Seq is the page cursor and the stream position. The dashboard keeps its
	// rows in this order.
	Seq int64 `json:"seq"`
}

// The wire shape of each kind: its kind value, the base fields and its detail.
type (
	NavigationEvent struct {
		Kind Kind `json:"kind" enum:"navigation"`
		Base
		Navigation
	}
	FormSubmittedEvent struct {
		Kind Kind `json:"kind" enum:"form_submitted"`
		Base
		FormSubmitted
	}
	AuditNavigationEvent struct {
		Kind Kind `json:"kind" enum:"navigation"`
		AuditBase
		Navigation
	}
	AuditFormSubmittedEvent struct {
		Kind Kind `json:"kind" enum:"form_submitted"`
		AuditBase
		FormSubmitted
	}
)

// Event is one key event as the extension logs it: one of the kinds above,
// chosen by kind. The tags hold the field rules.
type Event struct {
	Base
	Detail Detail
}

// AuditEvent is one audit log row as the dashboard reads it.
type AuditEvent struct {
	AuditBase
	Detail Detail
}

func (Event) Schema(r huma.Registry) *huma.Schema {
	return union(r, reflect.TypeFor[NavigationEvent](), reflect.TypeFor[FormSubmittedEvent]())
}

func (AuditEvent) Schema(r huma.Registry) *huma.Schema {
	return union(r, reflect.TypeFor[AuditNavigationEvent](), reflect.TypeFor[AuditFormSubmittedEvent]())
}

func union(r huma.Registry, navigation, formSubmitted reflect.Type) *huma.Schema {
	nav := r.Schema(navigation, true, "")
	form := r.Schema(formSubmitted, true, "")
	return &huma.Schema{
		OneOf: []*huma.Schema{nav, form},
		Discriminator: &huma.Discriminator{PropertyName: "kind", Mapping: map[string]string{
			string(KindNavigation): nav.Ref, string(KindFormSubmitted): form.Ref,
		}},
	}
}

func (e *Event) UnmarshalJSON(b []byte) error {
	var head struct{ Kind Kind }
	if err := json.Unmarshal(b, &head); err != nil {
		return err
	}
	switch head.Kind {
	case KindNavigation:
		var v NavigationEvent
		err := json.Unmarshal(b, &v)
		*e = Event{v.Base, v.Navigation}
		return err
	case KindFormSubmitted:
		var v FormSubmittedEvent
		err := json.Unmarshal(b, &v)
		*e = Event{v.Base, v.FormSubmitted}
		return err
	}
	return fmt.Errorf("unknown kind %q", head.Kind)
}

func (e Event) MarshalJSON() ([]byte, error) {
	switch d := e.Detail.(type) {
	case Navigation:
		return json.Marshal(NavigationEvent{KindNavigation, e.Base, d})
	case FormSubmitted:
		return json.Marshal(FormSubmittedEvent{KindFormSubmitted, e.Base, d})
	}
	return nil, fmt.Errorf("event %s has no detail", e.ID)
}

func (e AuditEvent) MarshalJSON() ([]byte, error) {
	switch d := e.Detail.(type) {
	case Navigation:
		return json.Marshal(AuditNavigationEvent{KindNavigation, e.AuditBase, d})
	case FormSubmitted:
		return json.Marshal(AuditFormSubmittedEvent{KindFormSubmitted, e.AuditBase, d})
	}
	return nil, fmt.Errorf("event %s has no detail", e.ID)
}
