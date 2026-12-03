package logs_test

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

	"github.com/mdijkstra-oss/nosey/backend/internal/logs"
	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

type sseMessage struct {
	Event, ID, Data string
	Comment         bool
}

// sseStream is an open GET /v1/events/stream response read in the background.
type sseStream struct {
	messages chan sseMessage
	cancel   context.CancelFunc
}

// openStream starts the stream and returns once the headers arrived, which is
// after the handler subscribed to the hub.
func openStream(t *testing.T, srv *httptest.Server, query string, header http.Header) *sseStream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/v1/events/stream?"+query, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		cancel()
		t.Fatalf("open stream: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("stream status %d", resp.StatusCode)
	}
	s := &sseStream{messages: make(chan sseMessage, 64), cancel: cancel}
	go readSSE(resp.Body, s.messages)
	t.Cleanup(func() {
		cancel()
		_ = resp.Body.Close()
	})
	return s
}

func readSSE(body io.Reader, out chan<- sseMessage) {
	defer close(out)
	sc := bufio.NewScanner(body)
	var m sseMessage
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			out <- m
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

// nextComment waits for a comment line such as ": ping".
func (s *sseStream) nextComment(timeout time.Duration) bool {
	deadline := time.After(timeout)
	for {
		select {
		case m, ok := <-s.messages:
			if !ok {
				return false
			}
			if m.Comment {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

// streamServer must be closed with t.Cleanup before any stream opens: cleanups
// run last-in first-out, so the streams end before Close waits for them.
func streamServer(api *logs.API) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/events/stream", api.Stream)
	return httptest.NewServer(mux)
}

func quietLog() *slog.Logger { return platform.NewLogger(io.Discard) }
