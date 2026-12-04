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
	ReceivedAt time.Time
	Location   Location
	Payload    Event
}

// Session is a session that a signed webhook created. EndedAt is nil while it runs.
type Session struct {
	ID        string
	StartedAt time.Time
	EndedAt   *time.Time
}

// Store is what the handler needs from the database.
type Store interface {
	// Session returns a session that came from a signed webhook. ok is false
	// for any other session id.
	Session(ctx context.Context, sessionID string) (s Session, ok bool, err error)
	// SessionStart returns the start of a session that came from a signed
	// webhook, ended or not. ok is false for any other session id.
	SessionStart(ctx context.Context, sessionID string) (startedAt time.Time, ok bool, err error)
	// Insert stores the record. A repeat of (session, client event id) is not an error.
	Insert(ctx context.Context, rec Record) error
}

// pgStore is the Store on the app role pool. It only ever INSERTs into audit_events.
type pgStore struct{ pool *pgxpool.Pool }

func (s *pgStore) Session(ctx context.Context, sessionID string) (Session, bool, error) {
	out := Session{ID: sessionID}
	err := s.pool.QueryRow(ctx,
		"SELECT started_at, ended_at FROM sessions WHERE session_id = $1", sessionID,
	).Scan(&out.StartedAt, &out.EndedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, false, nil
	}
	return out, err == nil, err
}

func (s *pgStore) SessionStart(ctx context.Context, sessionID string) (time.Time, bool, error) {
	got, ok, err := s.Session(ctx, sessionID)
	return got.StartedAt, ok, err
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
		rec.SessionID, rec.Payload.ID, string(rec.Payload.Detail.kind()), rec.OccurredAt, rec.ReceivedAt,
		rec.Location.Host, rec.Location.Path, rec.Location.PathPattern, rec.Location.Sensitive,
		string(payload),
	)
	return err
}
