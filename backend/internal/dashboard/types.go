package dashboard

import "github.com/mdijkstra-oss/nosey/backend/internal/wiretime"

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

type Event struct {
	ID          string             `json:"id"`
	SessionID   string             `json:"session_id"`
	Kind        Kind               `json:"kind" enum:"navigation,form_submitted"`
	OccurredAt  wiretime.Timestamp `json:"occurred_at"`
	ReceivedAt  wiretime.Timestamp `json:"received_at"`
	URL         string             `json:"url"`
	Host        string             `json:"host"`
	Path        string             `json:"path"`
	PathPattern string             `json:"path_pattern"`
	IsSensitive bool               `json:"is_sensitive"`
	Form        *Form              `json:"form,omitempty"`
	// Seq is the page cursor and the stream position. It is not part of the event JSON.
	Seq int64 `json:"-"`
}

// Form mirrors the ingest form; slices do not share types (AGENTS.md).
type Form struct {
	ID         *string `json:"id,omitempty"`
	Name       *string `json:"name,omitempty"`
	Action     *string `json:"action,omitempty"`
	Method     string  `json:"method" enum:"get,post,dialog"`
	FieldCount *int    `json:"field_count"`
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
