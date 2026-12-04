package webhook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Categories this backend subscribes to (INFRA.md, Webfuse setup).
const (
	CategorySessionStarted = "space.session.started"
	CategorySessionEnded   = "space.session.ended"
	CategoryClientLogAdded = "space.session.client_log_added"
)

// Envelope is the Webfuse webhook body (https://dev.webfu.se/webhooks/).
// Webfuse owns this schema, so unknown fields are ignored on purpose.
type Envelope struct {
	Category   string          `json:"category"`
	CreatedAt  *Time           `json:"created_at"`
	SequenceID ID              `json:"sequence_id"`
	Data       json.RawMessage `json:"data"`
}

// SessionData holds the fields of data this backend uses. data.link holds the
// session id in a URL and is deliberately not decoded.
type SessionData struct {
	SessionID string `json:"session_id"`
	SpaceID   ID     `json:"space_id"`
	StartedAt *Time  `json:"started_at"`
	EndTime   *Time  `json:"end_time"`
}

// ID is an identifier that the docs show as a number but do not specify;
// it accepts a JSON string or number and keeps the text.
type ID string

func (id *ID) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		*id = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*id = ID(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("id: want a string or a number: %w", err)
	}
	*id = ID(n.String())
	return nil
}

// Time is an ISO 8601 time. The docs give no exact layout, so it accepts
// RFC 3339 and, without a zone, assumes UTC.
type Time struct{ time.Time }

var timeLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999Z07:00"}

func (t *Time) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New("time: want a string")
	}
	for _, layout := range timeLayouts {
		if parsed, err := time.Parse(layout, s); err == nil {
			t.Time = parsed.UTC()
			return nil
		}
	}
	return fmt.Errorf("time: not ISO 8601: %q", s)
}

// Delivery is a verified session webhook, ready to store.
type Delivery struct {
	SequenceID string
	Ended      bool
	SessionID  string
	SpaceID    string
	StartedAt  time.Time
	EndedAt    time.Time
}

var errIncomplete = errors.New("webhook: missing field")

// delivery turns a session envelope into a Delivery. An ended session always
// gets an end time: end_time, or the envelope created_at when end_time is null.
func (e Envelope) delivery() (Delivery, error) {
	var data SessionData
	if err := json.Unmarshal(e.Data, &data); err != nil {
		return Delivery{}, err
	}
	d := Delivery{
		SequenceID: string(e.SequenceID),
		Ended:      e.Category == CategorySessionEnded,
		SessionID:  data.SessionID,
		SpaceID:    string(data.SpaceID),
	}
	if d.SequenceID == "" || d.SessionID == "" || d.SpaceID == "" || data.StartedAt == nil {
		return Delivery{}, errIncomplete
	}
	d.StartedAt = data.StartedAt.Time
	if d.Ended {
		switch {
		case data.EndTime != nil:
			d.EndedAt = data.EndTime.Time
		case e.CreatedAt != nil:
			d.EndedAt = e.CreatedAt.Time
		default:
			return Delivery{}, errIncomplete
		}
	}
	return d, nil
}
