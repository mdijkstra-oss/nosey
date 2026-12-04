// Package wiretime is the time format of the wire contract: RFC 3339, UTC,
// milliseconds (ARCHITECTURE.md, Wire contract).
package wiretime

import (
	"fmt"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

const Layout = "2006-01-02T15:04:05.000Z"

// Timestamp accepts and writes Layout only, so a valid fixture round-trips unchanged.
type Timestamp struct{ time.Time }

func New(t time.Time) Timestamp { return Timestamp{t.UTC()} }

func (t Timestamp) MarshalJSON() ([]byte, error) {
	return []byte(`"` + t.UTC().Format(Layout) + `"`), nil
}

func (t *Timestamp) UnmarshalJSON(b []byte) error {
	if len(b) < 2 || b[0] != '"' || b[len(b)-1] != '"' {
		return fmt.Errorf("timestamp: want a string in %s", Layout)
	}
	parsed, err := time.Parse(Layout, string(b[1:len(b)-1]))
	if err != nil {
		return fmt.Errorf("timestamp: want %s: %w", Layout, err)
	}
	t.Time = parsed
	return nil
}

// Schema lets Huma validate a request field before it is decoded.
func (Timestamp) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{
		Type:    huma.TypeString,
		Format:  "date-time",
		Pattern: `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$`,
	}
}
