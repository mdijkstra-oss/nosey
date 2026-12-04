package dashboard

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// A cursor is base64url of "<sort time>|<tie-break key>" (BACKEND.md, Common
// parameters). The time keeps microseconds, the Postgres precision, so a
// keyset comparison never skips or repeats a row.
const cursorTimeLayout = "2006-01-02T15:04:05.000000Z"

type Cursor struct {
	At  time.Time
	Key string
}

var errCursor = errors.New("invalid cursor")

func (c Cursor) Encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.At.UTC().Format(cursorTimeLayout) + "|" + c.Key))
}

func DecodeCursor(s string) (Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return Cursor{}, errCursor
	}
	at, key, ok := strings.Cut(string(raw), "|")
	if !ok || key == "" {
		return Cursor{}, errCursor
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return Cursor{}, errCursor
	}
	return Cursor{At: t, Key: key}, nil
}

// decodeEventCursor also checks the key is a UUID, so a bad cursor is a 422,
// not a database error. The key comes back in the canonical form Postgres reads.
func decodeEventCursor(s string) (Cursor, error) {
	c, err := DecodeCursor(s)
	if err != nil {
		return Cursor{}, errCursor
	}
	id, err := uuid.Parse(c.Key)
	if err != nil {
		return Cursor{}, errCursor
	}
	c.Key = id.String()
	return c, nil
}

func eventCursor(e Event) string {
	return Cursor{At: e.OccurredAt.Time, Key: e.ID}.Encode()
}

// A stream cursor is base64url of "seq:<n>", where n is the audit_events.seq
// of a row (BACKEND.md, Live updates). It is a different shape from the page
// cursor, so neither decodes as the other.
const seqCursorPrefix = "seq:"

// SeqCursor encodes a stream cursor.
func SeqCursor(seq int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(seqCursorPrefix + strconv.FormatInt(seq, 10)))
}

// DecodeSeqCursor decodes a stream cursor.
func DecodeSeqCursor(s string) (int64, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return 0, errCursor
	}
	digits, ok := strings.CutPrefix(string(raw), seqCursorPrefix)
	if !ok {
		return 0, errCursor
	}
	seq, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || seq < 0 {
		return 0, errCursor
	}
	return seq, nil
}

func sessionCursor(s Session) string {
	return Cursor{At: s.StartedAt.Time, Key: s.SessionID}.Encode()
}
