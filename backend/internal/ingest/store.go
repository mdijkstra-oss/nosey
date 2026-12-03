package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Record is one row for audit_events, already redacted.
type Record struct {
	SessionID  string
	OccurredAt time.Time
	Location   Location
	Payload    Event
}

// Store is what the handler needs from the database.
type Store interface {
	// LiveSession returns the start time of a session that came from a signed
	// webhook and has not ended. ok is false for any other session.
	LiveSession(ctx context.Context, sessionID string) (startedAt time.Time, ok bool, err error)
	// Insert stores the record. A repeat of (session, client event id) is not an error.
	Insert(ctx context.Context, rec Record) error
}

// PgStore is the Store on the app role pool. It only ever INSERTs into audit_events.
type PgStore struct{ pool *pgxpool.Pool }

func NewPgStore(pool *pgxpool.Pool) *PgStore { return &PgStore{pool: pool} }

func (s *PgStore) LiveSession(ctx context.Context, sessionID string) (time.Time, bool, error) {
	var started time.Time
	err := s.pool.QueryRow(ctx,
		"SELECT started_at FROM sessions WHERE session_id = $1 AND ended_at IS NULL", sessionID,
	).Scan(&started)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	return started, err == nil, err
}

// insertEvent notifies in the same statement, so the NOTIFY is sent exactly
// when the row commits, and a repeat (no row returned) sends none.
const insertEvent = `
WITH inserted AS (
    INSERT INTO audit_events
        (session_id, client_event_id, kind, occurred_at, host, path, path_pattern, is_sensitive, payload)
    VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb)
    ON CONFLICT (session_id, client_event_id) DO NOTHING
    RETURNING id
)
SELECT pg_notify('nosey_events', id::text) FROM inserted`

func (s *PgStore) Insert(ctx context.Context, rec Record) error {
	payload, err := json.Marshal(rec.Payload)
	if err != nil {
		return err
	}
	rows, err := s.pool.Query(ctx, insertEvent,
		rec.SessionID, rec.Payload.ID, string(rec.Payload.Kind), rec.OccurredAt,
		rec.Location.Host, rec.Location.Path, rec.Location.PathPattern, rec.Location.Sensitive,
		string(payload),
	)
	if err != nil {
		return err
	}
	rows.Close()
	return rows.Err()
}
