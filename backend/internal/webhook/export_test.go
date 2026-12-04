package webhook

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The test seams: the handler on a fake store, and the Postgres store on a test pool.

func NewWithStore(store Store, secret []byte, log *slog.Logger) *Handler {
	return newHandler(store, secret, log)
}

func NewPgStore(pool *pgxpool.Pool) Store { return &pgStore{pool: pool} }
