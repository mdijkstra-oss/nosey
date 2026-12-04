package events

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mdijkstra-oss/nosey/backend/internal/event"
)

// Record is one row for audit_events, already redacted.
type Record struct {
	SessionID  string
	OccurredAt time.Time
	ReceivedAt time.Time
	Location   Location
	Payload    event.Event
}

// Store is what the recorder needs from the database.
type Store interface {
	// SessionStart returns the start of a session that came from a signed
	// webhook, ended or not. ok is false for any other session id.
	SessionStart(ctx context.Context, sessionID string) (startedAt time.Time, ok bool, err error)
	// Insert stores the record. A repeat of (session, client event id) is not an error.
	Insert(ctx context.Context, rec Record) error
}

// pgStore is the Store on the app role pool. It only ever INSERTs into audit_events.
type pgStore struct{ pool *pgxpool.Pool }

func (s *pgStore) SessionStart(ctx context.Context, sessionID string) (time.Time, bool, error) {
	var started time.Time
	err := s.pool.QueryRow(ctx, "SELECT started_at FROM sessions WHERE session_id = $1", sessionID).Scan(&started)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	return started, err == nil, err
}

const insertEvent = `
INSERT INTO audit_events
    (session_id, client_event_id, kind, occurred_at, received_at, host, path, path_pattern, is_sensitive, payload)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb)
ON CONFLICT (session_id, client_event_id) DO NOTHING`

func (s *pgStore) Insert(ctx context.Context, rec Record) error {
	payload, err := json.Marshal(rec.Payload)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, insertEvent,
		rec.SessionID, rec.Payload.ID, string(rec.Payload.Detail.EventKind()), rec.OccurredAt, rec.ReceivedAt,
		rec.Location.Host, rec.Location.Path, rec.Location.PathPattern, rec.Location.Sensitive,
		string(payload),
	)
	return err
}
