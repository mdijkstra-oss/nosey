package webhook

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store persists a verified delivery.
type Store interface {
	// Apply stores d once. applied is false for a repeat of the same sequence id.
	Apply(ctx context.Context, d Delivery) (applied bool, err error)
}

// pgStore applies deliveries with the app role. The dedupe row and the
// session write share one transaction, so a failed write is retried by
// Webfuse instead of being taken for a repeat.
type pgStore struct{ pool *pgxpool.Pool }

const (
	insertDelivery = `INSERT INTO webhook_deliveries (sequence_id) VALUES ($1) ON CONFLICT DO NOTHING`

	insertStarted = `
INSERT INTO sessions (session_id, space_id, started_at)
VALUES ($1, $2, $3)
ON CONFLICT (session_id) DO NOTHING`

	// The WHERE keeps the first end time, so repeats and any delivery order end
	// in the same state. A new change_seq lets the dashboard streams see the end.
	upsertEnded = `
INSERT INTO sessions (session_id, space_id, started_at, ended_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (session_id) DO UPDATE SET ended_at = EXCLUDED.ended_at, change_seq = nextval('sessions_change_seq')
WHERE sessions.ended_at IS NULL`
)

func (s *pgStore) Apply(ctx context.Context, d Delivery) (bool, error) {
	applied := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, insertDelivery, d.SequenceID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil // a repeat delivery: this sequence_id was applied before
		}
		applied = true
		if d.Ended {
			_, err = tx.Exec(ctx, upsertEnded, d.SessionID, d.SpaceID, d.StartedAt, d.EndedAt)
		} else {
			_, err = tx.Exec(ctx, insertStarted, d.SessionID, d.SpaceID, d.StartedAt)
		}
		return err
	})
	return applied, err
}
