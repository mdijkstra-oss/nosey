package dashboard

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The test seams: a handler and a store on what the test picks.

func NewWithStore(store Store, cfg Config, log *slog.Logger) *Handler {
	return newHandler(store, cfg, log)
}

func NewPgStore(pool *pgxpool.Pool) Store { return &pgStore{pool: pool} }
