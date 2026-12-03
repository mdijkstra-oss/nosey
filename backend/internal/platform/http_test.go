package platform_test

import (
	"io"
	"net/http"
	"net/http/httptest"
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
	// 📦 Given the ingest CORS wrapper with one allowed origin
	cors := platform.NewCORS("https://extensions.example", platform.NewLogger(io.Discard))
	h := cors.Wrap(http.HandlerFunc(platform.Preflight))
	req := httptest.NewRequest(http.MethodOptions, "/v1/events", nil)
	req.Header.Set("Origin", "https://extensions.example")
	rec := httptest.NewRecorder()
	want := map[string]string{
		"Access-Control-Allow-Origin":  "https://extensions.example",
		"Access-Control-Allow-Methods": "POST",
		"Access-Control-Allow-Headers": "Content-Type, X-Session-Id",
		"Access-Control-Max-Age":       "600",
	}

	// ⚡ When the browser sends its preflight
	h.ServeHTTP(rec, req)

	// ✅ Then it gets 204 with the documented headers and no credentials header
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if rec.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Error("credentials header set")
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
