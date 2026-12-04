package dashboard

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgxlisten"
)

// The test seams: a hub, API and listener on a store and pool the test picks.

func NewHub(store Store, log *slog.Logger) *Hub { return newHub(store, log) }

func NewAPI(store Store, hub *Hub, cfg Config, log *slog.Logger) *API {
	return newAPI(store, hub, cfg, log)
}

func NewListener(pool *pgxpool.Pool, hub *Hub, log *slog.Logger) *pgxlisten.Listener {
	return newListener(pool, hub, log)
}

func NewPgStore(pool *pgxpool.Pool) Store { return &pgStore{pool: pool} }
