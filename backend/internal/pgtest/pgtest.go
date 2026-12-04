// Package pgtest gives integration tests a migrated database. It never skips:
// a test that passes without its database proves nothing.
package pgtest

import (
	"context"
	"crypto/rand"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mdijkstra-oss/nosey/backend/internal/migrations"
)

const (
	ownerEnv = "NOSEY_TEST_DATABASE_URL"
	appEnv   = "NOSEY_TEST_APP_DATABASE_URL"
	// The test database of infra/local/compose.yaml. CI sets the variables to its own service.
	localOwnerURL = "postgres://nosey_owner:owner-local-pw@localhost:55432/nosey_test?sslmode=disable"
	localAppURL   = "postgres://nosey_app:app-local-pw@localhost:55432/nosey_test?sslmode=disable"
	// migrations.Run waits up to two minutes for the database. A stopped one must fail fast.
	reachTimeout = 3 * time.Second
)

// DB holds one pool per role. Owner is for setup only; code under test uses App.
type DB struct {
	OwnerURL string
	AppURL   string
	Owner    *pgxpool.Pool
	App      *pgxpool.Pool
}

var (
	migrateOnce sync.Once
	errMigrate  error
)

// Open fails the test when the database is not reachable. Test packages run
// in parallel against one database, so tests isolate their rows with UniqueID.
func Open(t testing.TB) *DB {
	t.Helper()
	ownerURL, appURL := envOr(ownerEnv, localOwnerURL), envOr(appEnv, localAppURL)
	ctx := context.Background()
	migrateOnce.Do(func() {
		errMigrate = reach(ctx, ownerURL)
		if errMigrate == nil {
			errMigrate = migrations.Run(ctx, ownerURL, slog.New(slog.DiscardHandler))
		}
	})
	if errMigrate != nil {
		t.Fatalf("test database (start it with make -C backend up): %v", errMigrate)
	}
	owner, err := pgxpool.New(ctx, ownerURL)
	if err != nil {
		t.Fatalf("owner pool: %v", err)
	}
	t.Cleanup(owner.Close)
	app, err := pgxpool.New(ctx, appURL)
	if err != nil {
		t.Fatalf("app pool: %v", err)
	}
	t.Cleanup(app.Close)
	return &DB{OwnerURL: ownerURL, AppURL: appURL, Owner: owner, App: app}
}

// UniqueID returns prefix plus random text, so parallel test runs do not share rows.
func UniqueID(prefix string) string {
	return prefix + rand.Text()
}

// MustExec runs setup SQL as the owner role.
func (d *DB) MustExec(t testing.TB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Owner.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("setup sql: %v", err)
	}
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func reach(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, reachTimeout)
	defer cancel()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	return conn.Close(ctx)
}
