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
	"github.com/mdijkstra-oss/nosey/backend/internal/health"
	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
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
	pool, err := postgres.Connect(ctx, cfg.DatabaseURL, log)
	if err != nil {
		return fmt.Errorf("app database: %w", err)
	}
	defer pool.Close()

	ingestSlice, err := ingest.New(pool, cfg.ingestConfig(), log)
	if err != nil {
		return err
	}
	webhookSlice := webhook.New(pool, []byte(cfg.WebhookSecret), log)
	dashboardSlice := dashboard.New(pool, cfg.dashboardConfig(), log)
	go func() {
		// pgxlisten returns early only for a setup error (no Connect, no handlers).
		if err := dashboardSlice.Listen(ctx); err != nil && ctx.Err() == nil {
			log.Error("listen stopped", slog.String("error", err.Error()))
		}
	}()

	ln, err := net.Listen("tcp", ":"+cfg.Port)
	if err != nil {
		return err
	}
	return serve(ctx, log, ln, newRouter(log, cfg.APIDocs, health.New(), webhookSlice, ingestSlice, dashboardSlice), dashboardSlice.CloseStreams)
}
