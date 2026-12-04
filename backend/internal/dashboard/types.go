package dashboard

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

// The response types of the dashboard API (BACKEND.md, Log queries). Huma
// builds openapi.json from them, and the TypeScript types come from that.
// Slices are never nil here, so nullable:"false" keeps null out of the spec.

type Status string

const (
	StatusLive  Status = "live"
	StatusEnded Status = "ended"
)

type Session struct {
	SessionID string              `json:"session_id"`
	SpaceID   string              `json:"space_id"`
	StartedAt wiretime.Timestamp  `json:"started_at"`
	EndedAt   *wiretime.Timestamp `json:"ended_at" nullable:"true"`
	Status    Status              `json:"status" enum:"live,ended"`
	// Seq is the page cursor. ChangeSeq is the stream position: each insert
	// and each end draws a new one. Neither is part of the session JSON.
	Seq       int64 `json:"-"`
	ChangeSeq int64 `json:"-"`
}

type SessionsPage struct {
	Items      []Session `json:"items" nullable:"false"`
	NextCursor *int64    `json:"next_cursor"`
}

type Kind string

const (
	KindNavigation    Kind = "navigation"
	KindFormSubmitted Kind = "form_submitted"
)

// Base holds the fields every kind has.
type Base struct {
	ID          string             `json:"id"`
	SessionID   string             `json:"session_id"`
	OccurredAt  wiretime.Timestamp `json:"occurred_at"`
	ReceivedAt  wiretime.Timestamp `json:"received_at"`
	URL         string             `json:"url"`
	Host        string             `json:"host"`
	Path        string             `json:"path"`
	PathPattern string             `json:"path_pattern"`
	IsSensitive bool               `json:"is_sensitive"`
	// Seq is the page cursor and the stream position. It is not part of the event JSON.
	Seq int64 `json:"-"`
}

// Detail holds the fields of one kind. Each kind has its own type.
type Detail interface{ kind() Kind }

type Navigation struct{}

type FormSubmitted struct {
	Form Form `json:"form"`
}

func (Navigation) kind() Kind    { return KindNavigation }
func (FormSubmitted) kind() Kind { return KindFormSubmitted }

// Form mirrors the ingest form; slices do not share types (AGENTS.md).
type Form struct {
	ID         *string `json:"id,omitempty"`
	Name       *string `json:"name,omitempty"`
	Action     *string `json:"action,omitempty"`
	Method     string  `json:"method" enum:"get,post,dialog"`
	FieldCount *int    `json:"field_count"`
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
)

// Event is one audit log row: one of the kinds above, chosen by kind.
type Event struct {
	Base
	Detail Detail
}

func (Event) Schema(r huma.Registry) *huma.Schema {
	nav := r.Schema(reflect.TypeFor[NavigationEvent](), true, "")
	form := r.Schema(reflect.TypeFor[FormSubmittedEvent](), true, "")
	return &huma.Schema{
		OneOf: []*huma.Schema{nav, form},
		Discriminator: &huma.Discriminator{PropertyName: "kind", Mapping: map[string]string{
			string(KindNavigation): nav.Ref, string(KindFormSubmitted): form.Ref,
		}},
	}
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

type EventsPage struct {
	Items      []Event `json:"items" nullable:"false"`
	HeadCursor int64   `json:"head_cursor"`
	NextCursor *int64  `json:"next_cursor"`
}

type FacetValue[T string | bool] struct {
	Value T     `json:"value"`
	Count int64 `json:"count"`
}

type Facets struct {
	Kind        []FacetValue[string] `json:"kind" nullable:"false"`
	Host        []FacetValue[string] `json:"host" nullable:"false"`
	PathPattern []FacetValue[string] `json:"path_pattern" nullable:"false"`
	IsSensitive []FacetValue[bool]   `json:"is_sensitive" nullable:"false"`
	SessionID   []FacetValue[string] `json:"session_id" nullable:"false"`
}
