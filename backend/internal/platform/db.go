package platform

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mdijkstra-oss/nosey/backend/migrations"
)

// ConnectBudget is how long start-up keeps retrying the database (BACKEND.md, Migration at start).
const ConnectBudget = 60 * time.Second

// migrationLockKey is an arbitrary fixed pg_advisory_lock key. Every instance
// uses the same one, so two instances that start together run the SQL one after the other.
const migrationLockKey int64 = 0x6e6f736579 // "nosey"

// Migrate runs the embedded schema as the owner role, then closes that connection.
func Migrate(ctx context.Context, log *slog.Logger, ownerURL string) error {
	var conn *pgx.Conn
	err := Retry(ctx, log, "connect owner", ConnectBudget, DefaultBackoff, func(ctx context.Context) error {
		c, err := pgx.Connect(ctx, ownerURL)
		if err != nil {
			return err
		}
		conn = c
		return nil
	})
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx))

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLockKey); err != nil {
		return fmt.Errorf("migration lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", migrationLockKey)
	}()

	if err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, migrations.Schema)
		return err
	}); err != nil {
		return fmt.Errorf("migration: %w", err)
	}
	log.Info("migration done")
	return nil
}

// OpenPool opens the request pool with the app role and checks it answers.
func OpenPool(ctx context.Context, log *slog.Logger, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := Retry(ctx, log, "connect app", ConnectBudget, DefaultBackoff, pool.Ping); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
