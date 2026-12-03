package platform

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver "pgx", for goose
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/mdijkstra-oss/nosey/backend/migrations"
)

// ConnectBudget is how long start-up keeps retrying the database (BACKEND.md, Migration at start).
const ConnectBudget = 60 * time.Second

// migrationLockKey is an arbitrary fixed advisory lock key. Every instance
// uses the same one, so two instances that start together migrate one after the other.
const migrationLockKey int64 = 0x6e6f736579 // "nosey"

// A waiting instance tries the lock every second. The caller's context bounds
// the total wait, so the try count is only a ceiling.
const (
	migrationLockPoll  = 1
	migrationLockTries = 600
)

// Migrate runs the goose migrations, then the grants, as the owner role, then closes that connection.
func Migrate(ctx context.Context, log *slog.Logger, ownerURL string) error {
	db, err := sql.Open("pgx", ownerURL)
	if err != nil {
		return fmt.Errorf("parse DATABASE_OWNER_URL: %w", err)
	}
	defer db.Close()
	if err := Retry(ctx, log, "connect owner", ConnectBudget, DefaultBackoff, db.PingContext); err != nil {
		return err
	}

	locker, err := lock.NewPostgresSessionLocker(
		lock.WithLockID(migrationLockKey),
		lock.WithLockTimeout(migrationLockPoll, migrationLockTries),
	)
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("migration: %w", err)
	}
	if err := applyGrants(ctx, db); err != nil {
		return fmt.Errorf("grants: %w", err)
	}
	log.Info("migration done", slog.Int("applied", len(results)))
	return nil
}

// applyGrants takes the migration lock key as a transaction lock: two sessions
// that GRANT on one table at the same time can fail with "tuple concurrently updated".
func applyGrants(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLockKey); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, migrations.Grants); err != nil {
		return err
	}
	return tx.Commit()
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
