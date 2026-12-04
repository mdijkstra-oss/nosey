package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func localListener(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

func TestShutdownLetsAnInFlightWriteFinish(t *testing.T) {
	// 📦 Given a server with a request that is still writing
	ln := localListener(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var ctxErr atomic.Value
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		ctxErr.Store(context.Cause(r.Context()) == nil)
		w.WriteHeader(http.StatusCreated)
	})
	var streamsClosed atomic.Bool
	ctx, stop := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() {
		served <- serve(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), ln, h, func() { streamsClosed.Store(true) })
	}()
	status := make(chan int, 1)
	go func() {
		resp, err := http.Post("http://"+ln.Addr().String(), "application/json", nil)
		if err != nil {
			status <- 0
			return
		}
		resp.Body.Close()
		status <- resp.StatusCode
	}()
	<-started

	// ⚡ When the server shuts down, and the write ends after that
	stop()
	time.Sleep(100 * time.Millisecond)
	close(release)
	got := <-status
	serveErr := <-served

	// ✅ Then the write kept its context, the client got its answer, and the streams were closed
	if live, _ := ctxErr.Load().(bool); !live {
		t.Error("the request context ended during the shutdown")
	}
	if got != http.StatusCreated {
		t.Errorf("status = %d, want %d", got, http.StatusCreated)
	}
	if serveErr != nil {
		t.Errorf("serve = %v, want nil", serveErr)
	}
	if !streamsClosed.Load() {
		t.Error("closeStreams was not called")
	}
}
