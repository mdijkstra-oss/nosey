package main

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mdijkstra-oss/nosey/backend/internal/pgtest"
	"github.com/mdijkstra-oss/nosey/backend/internal/postgres"
)

const queryCanceled = "57014"

func TestAppPoolHasItsSizeAndStatementTimeout(t *testing.T) {
	// 📦 Given the app pool with a size of 3 and a statement timeout of 100 ms
	db := pgtest.Open(t)
	ctx := context.Background()
	pool, err := postgres.Connect(ctx, db.AppURL, slog.New(slog.DiscardHandler), postgres.Options{
		MaxConns: 3, StatementTimeout: 100 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	// ⚡ When a statement runs for longer than the timeout
	_, err = pool.Exec(ctx, "SELECT pg_sleep(2)")
	var pgErr *pgconn.PgError
	canceled := errors.As(err, &pgErr) && pgErr.Code == queryCanceled

	// ✅ Then Postgres cancels it, and the pool holds 3 connections at most
	if !canceled {
		t.Errorf("err = %v, want SQLSTATE %s", err, queryCanceled)
	}
	if got := pool.Config().MaxConns; got != 3 {
		t.Errorf("max connections = %d", got)
	}
}
