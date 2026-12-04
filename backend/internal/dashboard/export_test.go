package dashboard

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgxlisten"
)

// The test seams: a hub, API and listener on a store and URL the test picks.

func NewHub(store Store, log *slog.Logger) *Hub { return newHub(store, log) }

func NewAPI(store Store, hub *Hub, cfg Config, log *slog.Logger) *API {
	return newAPI(store, hub, cfg, log)
}

func NewListener(databaseURL string, hub *Hub, log *slog.Logger) *pgxlisten.Listener {
	return newListener(func(ctx context.Context) (*pgx.Conn, error) { return pgx.Connect(ctx, databaseURL) }, hub, log)
}

func NewPgStore(pool *pgxpool.Pool) Store { return &pgStore{pool: pool} }
