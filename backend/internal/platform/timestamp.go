package platform

import (
	"fmt"
	"time"
)

// MillisLayout is the wire time format: RFC 3339, UTC, milliseconds (ARCHITECTURE.md, wire contract).
const MillisLayout = "2006-01-02T15:04:05.000Z"

// Timestamp is a time on the wire. It accepts and writes MillisLayout only, so
// a valid fixture round-trips unchanged.
type Timestamp struct{ time.Time }

func NewTimestamp(t time.Time) Timestamp { return Timestamp{t.UTC()} }

func (t Timestamp) MarshalJSON() ([]byte, error) {
	return []byte(`"` + t.UTC().Format(MillisLayout) + `"`), nil
}

func (t *Timestamp) UnmarshalJSON(b []byte) error {
	if len(b) < 2 || b[0] != '"' || b[len(b)-1] != '"' {
		return fmt.Errorf("timestamp: want a string in %s", MillisLayout)
	}
	parsed, err := time.Parse(MillisLayout, string(b[1:len(b)-1]))
	if err != nil {
		return fmt.Errorf("timestamp: want %s: %w", MillisLayout, err)
	}
	t.Time = parsed
	return nil
}
