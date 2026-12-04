package dashboard

import (
	"errors"
	"fmt"

	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

// The response types of the dashboard API (BACKEND.md, Log queries). Validate
// guards the producer side of the wire contract: the contract test feeds the
// invalid fixtures through it.

type Status string

const (
	StatusLive  Status = "live"
	StatusEnded Status = "ended"
)

type Session struct {
	SessionID string              `json:"session_id"`
	SpaceID   string              `json:"space_id"`
	StartedAt wiretime.Timestamp  `json:"started_at"`
	EndedAt   *wiretime.Timestamp `json:"ended_at"`
	Status    Status              `json:"status"`
	// Seq is the page cursor. It is not part of the session JSON.
	Seq int64 `json:"-"`
}

type SessionsPage struct {
	Items      []Session `json:"items"`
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
	Kind        Kind               `json:"kind"`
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
	Method     string  `json:"method"`
	FieldCount *int    `json:"field_count"`
}

type EventsPage struct {
	Items      []Event `json:"items"`
	HeadCursor int64   `json:"head_cursor"`
	NextCursor *int64  `json:"next_cursor"`
}

type FacetValue[T string | bool] struct {
	Value T     `json:"value"`
	Count int64 `json:"count"`
}

type Facets struct {
	Kind        []FacetValue[string] `json:"kind"`
	Host        []FacetValue[string] `json:"host"`
	PathPattern []FacetValue[string] `json:"path_pattern"`
	IsSensitive []FacetValue[bool]   `json:"is_sensitive"`
	SessionID   []FacetValue[string] `json:"session_id"`
}

var errContract = errors.New("dashboard contract")

func (s Session) Validate() error {
	switch {
	case s.Status == StatusLive && s.EndedAt == nil, s.Status == StatusEnded && s.EndedAt != nil:
		return nil
	default:
		return fmt.Errorf("%w: status %q does not match ended_at", errContract, s.Status)
	}
}

func (p SessionsPage) Validate() error {
	if p.Items == nil {
		return fmt.Errorf("%w: items is null", errContract)
	}
	for _, s := range p.Items {
		if err := s.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (e Event) Validate() error {
	switch e.Kind {
	case KindNavigation:
		if e.Form != nil {
			return fmt.Errorf("%w: navigation with form", errContract)
		}
	case KindFormSubmitted:
		if e.Form == nil {
			return fmt.Errorf("%w: form_submitted without form", errContract)
		}
	default:
		return fmt.Errorf("%w: unknown kind %q", errContract, e.Kind)
	}
	return nil
}

func (p EventsPage) Validate() error {
	if p.Items == nil {
		return fmt.Errorf("%w: items is null", errContract)
	}
	for _, e := range p.Items {
		if err := e.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (f Facets) Validate() error {
	if f.Kind == nil || f.Host == nil || f.PathPattern == nil || f.IsSensitive == nil || f.SessionID == nil {
		return fmt.Errorf("%w: every facet must be present", errContract)
	}
	return nil
}
