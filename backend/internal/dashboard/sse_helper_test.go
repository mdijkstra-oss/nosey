package dashboard_test

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/mdijkstra-oss/nosey/backend/internal/dashboard"
)

var testLogin = dashboard.Login{User: "nosey", Password: "test-password"}

func quietLog() *slog.Logger { return slog.New(slog.DiscardHandler) }

// newRouter serves the dashboard routes through Huma on chi, as the server does.
func newRouter(api *dashboard.API) http.Handler {
	router := chi.NewMux()
	api.Register(humachi.New(router, huma.DefaultConfig("test", "1.0.0")))
	return router
}

// streamServer must be closed with t.Cleanup before any stream opens: cleanups
// run last-in first-out, so the streams end before Close waits for them. The
// short ping lets openStream see when the stream is live.
func streamServer(store dashboard.Store, hub *dashboard.Hub, cfg dashboard.Config) *httptest.Server {
	cfg.Login = testLogin
	cfg.Ping = 20 * time.Millisecond
	return httptest.NewServer(newRouter(dashboard.NewAPI(store, hub, cfg, quietLog())))
}

type sseMessage struct {
	Event, ID, Data string
	Comment         bool
}

// sseStream is an open GET /v1/events/stream response read in the background.
type sseStream struct {
	messages chan sseMessage
	live     chan struct{}
}

// openStream returns once the first ping arrived. The stream sends it after it
// subscribed to the hub and sent the backlog, so a row notified later reaches it.
func openStream(t *testing.T, srv *httptest.Server, query string, header http.Header) *sseStream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/v1/events/stream?"+query, nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	req.SetBasicAuth(testLogin.User, testLogin.Password)
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		cancel()
		t.Fatalf("open stream: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		_ = resp.Body.Close()
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status %d", resp.StatusCode)
	}
	s := &sseStream{messages: make(chan sseMessage, 1024), live: make(chan struct{})}
	go readSSE(resp.Body, s)
	select {
	case <-s.live:
	case <-time.After(5 * time.Second):
		t.Fatal("no ping from the stream")
	}
	return s
}

func readSSE(body io.Reader, s *sseStream) {
	defer close(s.messages)
	sc := bufio.NewScanner(body)
	var m sseMessage
	live := false
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			if m.Comment && !live {
				live = true
				close(s.live)
			}
			s.messages <- m
			m = sseMessage{}
		case strings.HasPrefix(line, ":"):
			m.Comment = true
		case strings.HasPrefix(line, "event: "):
			m.Event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "id: "):
			m.ID = strings.TrimPrefix(line, "id: ")
		case strings.HasPrefix(line, "data: "):
			m.Data = strings.TrimPrefix(line, "data: ")
		}
	}
}

// next returns up to n non-comment messages, or fewer when timeout passes first.
func (s *sseStream) next(n int, timeout time.Duration) []sseMessage {
	return s.nextMatching(n, timeout, func(sseMessage) bool { return true })
}

// nextMatching is next for the messages keep accepts. Test packages share one
// database, so a stream also sees the rows and session changes of other tests.
func (s *sseStream) nextMatching(n int, timeout time.Duration, keep func(sseMessage) bool) []sseMessage {
	var got []sseMessage
	deadline := time.After(timeout)
	for len(got) < n {
		select {
		case m, ok := <-s.messages:
			if !ok {
				return got
			}
			if !m.Comment && keep(m) {
				got = append(got, m)
			}
		case <-deadline:
			return got
		}
	}
	return got
}
