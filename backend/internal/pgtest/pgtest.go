// Package pgtest gives integration tests a migrated database, or skips them.
package pgtest

import (
	"context"
	"crypto/rand"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mdijkstra-oss/nosey/backend/internal/migrations"
)

const (
	ownerEnv = "NOSEY_TEST_DATABASE_URL"
	appEnv   = "NOSEY_TEST_APP_DATABASE_URL"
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

// Open skips the test when the database variables are unset. Test packages run
// in parallel against one database, so tests isolate their rows with UniqueID.
func Open(t testing.TB) *DB {
	t.Helper()
	ownerURL, appURL := os.Getenv(ownerEnv), os.Getenv(appEnv)
	if ownerURL == "" || appURL == "" {
		t.Skipf("integration test: set %s and %s (see backend/.env.example, docker compose up -d)", ownerEnv, appEnv)
	}
	ctx := context.Background()
	migrateOnce.Do(func() { errMigrate = Migrate(ctx, ownerURL) })
	if errMigrate != nil {
		t.Fatalf("migrate test database: %v", errMigrate)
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

// Migrate applies the migrations as the owner role, as the server does at start.
func Migrate(ctx context.Context, ownerURL string) error {
	db, err := migrations.Open(ownerURL)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = migrations.Apply(ctx, db)
	return err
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
