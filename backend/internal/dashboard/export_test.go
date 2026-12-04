package dashboard

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The test seams: an API and a store on what the test picks.

func NewAPI(store Store, cfg Config, log *slog.Logger) *API { return newAPI(store, cfg, log) }

func NewPgStore(pool *pgxpool.Pool) Store { return &pgStore{pool: pool} }
