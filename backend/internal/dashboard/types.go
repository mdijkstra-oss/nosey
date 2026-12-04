package dashboard

import (
	"github.com/mdijkstra-oss/nosey/backend/internal/event"
	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

// The response types of the dashboard API (BACKEND.md, Log queries). Huma
// builds openapi.json from them, and the TypeScript types come from that.
// Slices are never nil here, so nullable:"false" keeps null out of the spec.

type Status string

// A session without an end is live until event.MaxSessionAge after its start,
// then stale: its ended webhook was lost, and it takes no more entries.
const (
	StatusLive  Status = "live"
	StatusStale Status = "stale"
	StatusEnded Status = "ended"
)

type Session struct {
	SessionID string              `json:"session_id"`
	SpaceID   string              `json:"space_id"`
	StartedAt wiretime.Timestamp  `json:"started_at"`
	EndedAt   *wiretime.Timestamp `json:"ended_at" nullable:"true"`
	Status    Status              `json:"status" enum:"live,stale,ended"`
	// Seq is the page cursor. ChangeSeq is the stream position: each insert
	// and each end draws a new one. Neither is part of the session JSON.
	Seq       int64 `json:"-"`
	ChangeSeq int64 `json:"-"`
}

type SessionsPage struct {
	Items      []Session `json:"items" nullable:"false"`
	NextCursor *int64    `json:"next_cursor"`
}

type EventsPage struct {
	Items      []event.AuditEvent `json:"items" nullable:"false"`
	HeadCursor int64              `json:"head_cursor"`
	NextCursor *int64             `json:"next_cursor"`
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
