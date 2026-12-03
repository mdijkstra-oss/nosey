package platform_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

var okHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

func TestBasicAuth(t *testing.T) {
	cases := []struct {
		name       string
		user, pass string
		send       bool
		want       int
	}{
		{"no credentials", "", "", false, http.StatusUnauthorized},
		{"wrong password", "nosey", "wrong", true, http.StatusUnauthorized},
		{"wrong user", "other", "test-password", true, http.StatusUnauthorized},
		{"right credentials", "nosey", "test-password", true, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given a guarded handler and a request
			h := platform.BasicAuth("nosey", "test-password")(okHandler)
			req := httptest.NewRequest(http.MethodGet, "/v1/events", nil)
			if tc.send {
				req.SetBasicAuth(tc.user, tc.pass)
			}
			rec := httptest.NewRecorder()

			// ⚡ When the request is served
			h.ServeHTTP(rec, req)

			// ✅ Then only the right credentials pass, and a refusal asks the browser for a password
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			if tc.want == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") == "" {
				t.Error("401 without WWW-Authenticate")
			}
		})
	}
}

func TestCORSPreflight(t *testing.T) {
	cases := []struct {
		name    string
		allowed string
		origin  string
		want    map[string]string
	}{
		{"allowed origin", "https://extensions.example", "https://extensions.example", map[string]string{
			"Access-Control-Allow-Origin":  "https://extensions.example",
			"Access-Control-Allow-Methods": "POST",
			"Access-Control-Allow-Headers": "content-type,x-session-id",
			"Access-Control-Max-Age":       "600",
		}},
		{"any origin", "*", "https://extensions.example", map[string]string{
			"Access-Control-Allow-Origin": "*",
			"Access-Control-Max-Age":      "600",
		}},
		{"other origin", "https://extensions.example", "https://evil.example", map[string]string{
			"Access-Control-Allow-Origin":  "",
			"Access-Control-Allow-Methods": "",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given the ingest CORS wrapper and a browser preflight
			h := platform.NewCORS(tc.allowed, platform.NewLogger(io.Discard)).Wrap(okHandler)
			req := httptest.NewRequest(http.MethodOptions, "/v1/events", nil)
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Access-Control-Request-Method", "POST")
			req.Header.Set("Access-Control-Request-Headers", "content-type,x-session-id")
			rec := httptest.NewRecorder()

			// ⚡ When the preflight is served
			h.ServeHTTP(rec, req)

			// ✅ Then it gets 204 without auth, the documented headers only for the allowed origin, and no credentials header
			if rec.Code != http.StatusNoContent {
				t.Fatalf("status = %d", rec.Code)
			}
			for k, v := range tc.want {
				if got := rec.Header().Get(k); got != v {
					t.Errorf("%s = %q, want %q", k, got, v)
				}
			}
			if rec.Header().Get("Access-Control-Allow-Credentials") != "" {
				t.Error("credentials header set")
			}
		})
	}
}

func TestCORSLogsEachOriginOnce(t *testing.T) {
	// 📦 Given the ingest CORS wrapper that logs to a buffer
	var buf bytes.Buffer
	h := platform.NewCORS("*", platform.NewLogger(&buf)).Wrap(okHandler)
	origins := []string{"https://a.example", "https://a.example", "https://b.example", ""}

	// ⚡ When requests arrive from these origins
	for _, o := range origins {
		req := httptest.NewRequest(http.MethodPost, "/v1/events", nil)
		if o != "" {
			req.Header.Set("Origin", o)
		}
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	// ✅ Then each distinct origin is logged once
	if n := strings.Count(buf.String(), "ingest origin seen"); n != 2 {
		t.Errorf("logged %d times, want 2:\n%s", n, buf.String())
	}
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name   string
		remote string
		xff    []string
		want   string
	}{
		{"remote address", "203.0.113.7:5555", nil, "203.0.113.7"},
		{"gateway appends the caller last", "10.0.0.1:1", []string{"198.51.100.1, 203.0.113.9"}, "203.0.113.9"},
		{"last header wins", "10.0.0.1:1", []string{"198.51.100.1", "203.0.113.10"}, "203.0.113.10"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given a request with a forged first X-Forwarded-For entry
			req := httptest.NewRequest(http.MethodPost, "/v1/events", nil)
			req.RemoteAddr = tc.remote
			for _, v := range tc.xff {
				req.Header.Add("X-Forwarded-For", v)
			}

			// ⚡ When the client address is read
			got := platform.ClientIP(req)

			// ✅ Then it is the entry the gateway wrote
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWriteErrorShape(t *testing.T) {
	// 📦 Given a recorder
	rec := httptest.NewRecorder()

	// ⚡ When an error is written
	platform.WriteError(rec, http.StatusTooManyRequests, "rate_limited")

	// ✅ Then the body is the one error shape
	if rec.Code != http.StatusTooManyRequests || rec.Body.String() != `{"error":"rate_limited"}` {
		t.Errorf("got %d %s", rec.Code, rec.Body.String())
	}
}
