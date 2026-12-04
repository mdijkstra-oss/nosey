package dashboard

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Each cursor type is a TextUnmarshaler, so Huma refuses a bad value with 422
// before a handler runs. The zero value means "no cursor".

// A page cursor is base64url of "<sort time>|<tie-break key>" (BACKEND.md,
// Common parameters). The time keeps microseconds, the Postgres precision, so
// a keyset comparison never skips or repeats a row.
const cursorTimeLayout = "2006-01-02T15:04:05.000000Z"

var errCursor = errors.New("invalid cursor")

// EventCursor is the (occurred_at, id) of the last row of a GET /v1/events page.
type EventCursor struct {
	At time.Time
	ID string
}

func eventCursor(e Event) string { return EventCursor{At: e.OccurredAt.Time, ID: e.ID}.String() }

func (c EventCursor) IsZero() bool   { return c.ID == "" }
func (c EventCursor) String() string { return encodeKeyed(c.At, c.ID) }

// UnmarshalText also checks the id is a UUID, so a bad cursor is a 422, not a
// database error. The id is kept in the canonical form Postgres reads.
func (c *EventCursor) UnmarshalText(b []byte) error {
	at, key, err := decodeKeyed(b)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(key)
	if err != nil {
		return errCursor
	}
	*c = EventCursor{At: at, ID: id.String()}
	return nil
}

// SessionCursor is the (started_at, session_id) of the last row of a GET /v1/sessions page.
type SessionCursor struct {
	At        time.Time
	SessionID string
}

func sessionCursor(s Session) string {
	return SessionCursor{At: s.StartedAt.Time, SessionID: s.SessionID}.String()
}

func (c SessionCursor) IsZero() bool   { return c.SessionID == "" }
func (c SessionCursor) String() string { return encodeKeyed(c.At, c.SessionID) }

func (c *SessionCursor) UnmarshalText(b []byte) error {
	at, key, err := decodeKeyed(b)
	if err != nil {
		return err
	}
	*c = SessionCursor{At: at, SessionID: key}
	return nil
}

func encodeKeyed(at time.Time, key string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(cursorTimeLayout) + "|" + key))
}

func decodeKeyed(b []byte) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(string(b), "="))
	if err != nil {
		return time.Time{}, "", errCursor
	}
	at, key, ok := strings.Cut(string(raw), "|")
	if !ok || key == "" {
		return time.Time{}, "", errCursor
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return time.Time{}, "", errCursor
	}
	return t, key, nil
}

// A stream cursor is base64url of "seq:<n>", where n is the audit_events.seq
// of a row (BACKEND.md, Live updates). It is a different shape from a page
// cursor, so neither decodes as the other.
const seqCursorPrefix = "seq:"

// SeqCursor is a stream position. It is a struct, not an integer, because
// seq 0 (an empty table) is a position and the zero value means "now".
type SeqCursor struct {
	Seq int64
	set bool
}

func NewSeqCursor(seq int64) SeqCursor { return SeqCursor{Seq: seq, set: true} }

func (c SeqCursor) IsZero() bool { return !c.set }

func (c SeqCursor) String() string {
	return base64.RawURLEncoding.EncodeToString([]byte(seqCursorPrefix + strconv.FormatInt(c.Seq, 10)))
}

func (c *SeqCursor) UnmarshalText(b []byte) error {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(string(b), "="))
	if err != nil {
		return errCursor
	}
	digits, ok := strings.CutPrefix(string(raw), seqCursorPrefix)
	if !ok {
		return errCursor
	}
	seq, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || seq < 0 {
		return errCursor
	}
	*c = NewSeqCursor(seq)
	return nil
}
