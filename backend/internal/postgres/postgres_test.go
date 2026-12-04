package postgres_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/postgres"
)

func TestConnectGivesUpWhenTheContextEnds(t *testing.T) {
	// 📦 Given a database address where nothing answers and a short deadline
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()

	// ⚡ When the pool connects
	pool, err := postgres.Connect(ctx, "postgres://nosey@127.0.0.1:1/nosey?connect_timeout=1", slog.New(slog.DiscardHandler), postgres.Options{})

	// ✅ Then it returns an error at the deadline, not after the full retry budget
	if err == nil || pool != nil {
		t.Fatalf("pool %v, err %v", pool, err)
	}
	if waited := time.Since(start); waited > 5*time.Second {
		t.Errorf("waited %v", waited)
	}
}

func TestConnectRefusesABadURL(t *testing.T) {
	// 📦 Given a URL that is not a connection string
	url := "postgres://nosey@127.0.0.1:not-a-port/nosey"

	// ⚡ When the pool connects
	pool, err := postgres.Connect(context.Background(), url, slog.New(slog.DiscardHandler), postgres.Options{})

	// ✅ Then it fails at once without a pool
	if err == nil || pool != nil {
		t.Fatalf("pool %v, err %v", pool, err)
	}
}
