package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const shutdownGrace = 10 * time.Second

// serve runs the HTTP server on ln until ctx ends, then shuts it down
// gracefully. Request contexts do not end with ctx: an ingest or webhook write
// that is in flight commits before the server stops. closeStreams ends the
// open SSE streams, which would otherwise hold the shutdown for the full grace.
func serve(ctx context.Context, log *slog.Logger, ln net.Listener, h http.Handler, closeStreams func()) error {
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	srv.RegisterOnShutdown(closeStreams)

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", slog.String("addr", ln.Addr().String()))
		errc <- srv.Serve(ln)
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
