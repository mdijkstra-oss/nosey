// Package migrations holds the database schema and applies it (BACKEND.md, Database schema).
package migrations

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/mdijkstra-oss/nosey/backend/internal/postgres"
)

//go:embed 0*.sql
var files embed.FS

// grants is not a goose migration: it runs at every start, so drifted grants are reset.
//
//go:embed grants.sql
var grants string

// lockKey is an arbitrary fixed advisory lock key. Every instance uses the
// same one, so two instances that start together migrate one after the other.
const lockKey int64 = 0x6e6f736579 // "nosey"

// A waiting instance tries the lock every second. The caller's context bounds
// the total wait, so the try count is only a ceiling.
const (
	lockPollSeconds = 1
	lockTries       = 600
)

// runTimeout bounds the whole start-up migration, the wait for the migration
// lock included, so a stuck peer fails the start instead of hanging it.
const runTimeout = 2 * time.Minute

// Run is the start-up migration (BACKEND.md, Migration at start): it waits for
// the database as the owner role, applies the migrations that are not applied
// yet, then the grants, and closes the owner connection.
func Run(ctx context.Context, ownerURL string, log *slog.Logger) error {
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	pool, err := postgres.Connect(ctx, ownerURL, log, postgres.Options{})
	if err != nil {
		return fmt.Errorf("owner database: %w", err)
	}
	defer pool.Close()
	// goose needs database/sql. Closing this handle leaves the pool open.
	owner := stdlib.OpenDBFromPool(pool)
	defer owner.Close()
	applied, err := apply(ctx, owner)
	if err != nil {
		return err
	}
	log.Info("migration done", slog.Int("applied", applied))
	return nil
}

func apply(ctx context.Context, owner *sql.DB) (int, error) {
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockID(lockKey), lock.WithLockTimeout(lockPollSeconds, lockTries))
	if err != nil {
		return 0, err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, owner, files, goose.WithSessionLocker(locker))
	if err != nil {
		return 0, err
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return 0, fmt.Errorf("migration: %w", err)
	}
	if err := applyGrants(ctx, owner); err != nil {
		return 0, fmt.Errorf("grants: %w", err)
	}
	return len(results), nil
}

// applyGrants takes the lock key as a transaction lock: two sessions that
// GRANT on one table at the same time can fail with "tuple concurrently updated".
func applyGrants(ctx context.Context, owner *sql.DB) error {
	tx, err := owner.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, grants); err != nil {
		return err
	}
	return tx.Commit()
}
