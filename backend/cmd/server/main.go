// Command server is the composition root: config, migration at start, wiring and the HTTP server.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
	"github.com/mdijkstra-oss/nosey/backend/internal/logs"
	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
	"github.com/mdijkstra-oss/nosey/backend/internal/webhook"
)

const (
	shutdownGrace  = 10 * time.Second
	migrateTimeout = 2 * time.Minute
)

func main() {
	log := platform.NewLogger(os.Stdout)
	if err := run(log); err != nil {
		log.Error("server stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	if err := platform.LoadDotEnv(".env"); err != nil {
		return err
	}
	cfg, err := platform.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Bounds the wait for the advisory lock too, so a stuck peer fails the start instead of hanging it.
	migrateCtx, cancelMigrate := context.WithTimeout(ctx, migrateTimeout)
	defer cancelMigrate()
	if err := platform.Migrate(migrateCtx, log, cfg.DatabaseOwnerURL); err != nil {
		return err
	}
	pool, err := platform.OpenPool(ctx, log, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	logStore := logs.NewPgStore(pool)
	hub := logs.NewHub(logStore, log)
	listener := platform.NewListener(cfg.DatabaseURL, map[string]platform.NotifyFunc{
		"nosey_events":   hub.OnEvent,
		"nosey_sessions": hub.OnSession,
	}, log).OnReconnect(hub.DropAll)
	go listener.Run(ctx)

	mux := newMux(cfg, log, Slices{
		Webhook: webhook.NewHandler(cfg.WebhookSecret, webhook.NewPgStore(pool), log),
		Ingest:  ingest.NewHandler(ingest.NewPgStore(pool), cfg.SensitivePaths, log),
		Logs:    logs.NewAPI(logStore, hub, log),
	})
	return serve(ctx, log, cfg.Port, platform.AccessLog(log, mux))
}

// Slices holds the handler of each feature slice.
type Slices struct {
	Webhook http.Handler
	Ingest  http.Handler
	Logs    *logs.API
}

// newMux is the route table of BACKEND.md (Endpoints).
func newMux(cfg platform.Config, log *slog.Logger, s Slices) *http.ServeMux {
	cors := platform.NewCORS(cfg.CORSOrigin, log)
	auth := platform.BasicAuth(cfg.BasicAuthUser, cfg.BasicAuthPassword)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("POST /webhooks/webfuse", s.Webhook)
	// cors.Wrap answers a real preflight itself. An OPTIONS without Access-Control-Request-Method reaches the 204 below.
	mux.Handle("OPTIONS /v1/events", cors.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))
	mux.Handle("POST /v1/events", cors.Wrap(s.Ingest))
	mux.Handle("GET /v1/auth", auth(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))
	mux.Handle("GET /v1/sessions", auth(http.HandlerFunc(s.Logs.Sessions)))
	mux.Handle("GET /v1/events", auth(http.HandlerFunc(s.Logs.Events)))
	mux.Handle("GET /v1/events/facets", auth(http.HandlerFunc(s.Logs.Facets)))
	mux.Handle("GET /v1/events/stream", auth(http.HandlerFunc(s.Logs.Stream)))
	return mux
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
