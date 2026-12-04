// Command server reads the config, migrates the database, builds the slices and serves them.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/mdijkstra-oss/nosey/backend/internal/dashboard"
	"github.com/mdijkstra-oss/nosey/backend/internal/events"
	"github.com/mdijkstra-oss/nosey/backend/internal/health"
	"github.com/mdijkstra-oss/nosey/backend/internal/migrations"
	"github.com/mdijkstra-oss/nosey/backend/internal/postgres"
	"github.com/mdijkstra-oss/nosey/backend/internal/webhook"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("server stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := migrations.Run(ctx, cfg.DatabaseOwnerURL, log); err != nil {
		return err
	}
	pool, err := postgres.Connect(ctx, cfg.DatabaseURL, log, postgres.Options{
		MaxConns:         cfg.DatabasePoolSize,
		StatementTimeout: cfg.DatabaseStatementTimeout,
	})
	if err != nil {
		return fmt.Errorf("app database: %w", err)
	}
	defer pool.Close()

	recorder, err := events.New(pool, cfg.SensitivePaths)
	if err != nil {
		return err
	}
	webhookSlice := webhook.New(pool, recordEvents(recorder), []byte(cfg.WebhookSecret), log)
	dashboardSlice := dashboard.New(pool, dashboard.Config{Shutdown: ctx.Done()}, log)

	ln, err := net.Listen("tcp", ":"+cfg.Port)
	if err != nil {
		return err
	}
	return serve(ctx, log, ln, newRouter(log, cfg.APIDocs, health.New(), webhookSlice, recorder, dashboardSlice))
}
