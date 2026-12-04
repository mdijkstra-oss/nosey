package webhook

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The test seams: the handler on fake stores, and the Postgres store on a test pool.

func NewWithStore(store Store, record RecordFunc, secret []byte, now func() time.Time, log *slog.Logger) *Handler {
	return newHandler(store, record, secret, now, log)
}

func NewPgStore(pool *pgxpool.Pool) Store { return &pgStore{pool: pool} }
