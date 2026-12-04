// Command server is the composition root: config, migration at start, wiring and the HTTP server.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/cenkalti/backoff/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/mdijkstra-oss/nosey/backend/internal/dashboard"
	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
	"github.com/mdijkstra-oss/nosey/backend/internal/migrations"
	"github.com/mdijkstra-oss/nosey/backend/internal/webhook"
)

const (
	shutdownGrace = 10 * time.Second
	// migrateTimeout bounds the wait for the migration lock too, so a stuck
	// peer fails the start instead of hanging it.
	migrateTimeout = 2 * time.Minute
	// connectBudget: Scaleway says private network connections "can
	// occasionally fail" and asks for retries (BACKEND.md, Migration at start).
	connectBudget = 60 * time.Second
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("server stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	// godotenv keeps variables the environment already holds. Production has no .env file.
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	cfg, err := env.ParseAs[config]()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := migrate(ctx, log, cfg.DatabaseOwnerURL); err != nil {
		return err
	}
	pool, err := openPool(ctx, log, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	ingestHandler, err := ingest.New(ingest.NewPgStore(pool), ingest.Config{
		SensitivePaths: cfg.SensitivePaths,
		CORSOrigin:     cfg.CORSOrigin,
		PerIP:          ingest.PerIPRate,
		PerSession:     ingest.PerSessionRate,
	}, log)
	if err != nil {
		return err
	}
	logStore := dashboard.NewPgStore(pool)
	hub := dashboard.NewHub(logStore, log)
	go func() { _ = dashboard.NewListener(cfg.DatabaseURL, hub, log).Listen(ctx) }()

	router := newRouter(log,
		webhook.New([]byte(cfg.WebhookSecret), webhook.NewPgStore(pool), log),
		ingestHandler,
		dashboard.NewAPI(logStore, hub, dashboard.Login{User: cfg.BasicAuthUser, Password: cfg.BasicAuthPassword}, log),
	)
	return serve(ctx, log, cfg.Port, router)
}

func migrate(ctx context.Context, log *slog.Logger, ownerURL string) error {
	ctx, cancel := context.WithTimeout(ctx, migrateTimeout)
	defer cancel()
	owner, err := migrations.Open(ownerURL)
	if err != nil {
		return err
	}
	defer owner.Close()
	if err := waitFor(ctx, log, "owner database", owner.PingContext); err != nil {
		return err
	}
	applied, err := migrations.Apply(ctx, owner)
	if err != nil {
		return err
	}
	log.Info("migration done", slog.Int("applied", applied))
	return nil
}

func openPool(ctx context.Context, log *slog.Logger, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	if err := waitFor(ctx, log, "app database", pool.Ping); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// waitFor retries ping with backoff: 1 s, doubling, at most 10 s, for up to connectBudget.
func waitFor(ctx context.Context, log *slog.Logger, what string, ping func(context.Context) error) error {
	_, err := backoff.Retry(ctx,
		func() (struct{}, error) { return struct{}{}, ping(ctx) },
		backoff.WithBackOff(&backoff.ExponentialBackOff{
			InitialInterval: time.Second,
			Multiplier:      2,
			MaxInterval:     10 * time.Second,
		}),
		backoff.WithMaxElapsedTime(connectBudget),
		backoff.WithNotify(func(err error, delay time.Duration) {
			log.Warn("retrying", slog.String("what", what), slog.Duration("delay", delay), slog.String("error", err.Error()))
		}),
	)
	return err
}

func serve(ctx context.Context, log *slog.Logger, port string, h http.Handler) error {
	// Request contexts derive from base, so shutdown can end open SSE streams.
	base, cancelBase := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelBase()

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return base },
	}
	srv.RegisterOnShutdown(cancelBase)

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", slog.String("addr", srv.Addr))
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
