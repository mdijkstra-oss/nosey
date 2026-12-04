package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/logs"
	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

type emptyLogs struct{ logs.Store }

func (emptyLogs) Sessions(context.Context, logs.SessionQuery) (logs.SessionsPage, error) {
	return logs.SessionsPage{Items: []logs.Session{}}, nil
}

func testMux() http.Handler {
	cfg := platform.Config{
		BasicAuthUser: "nosey", BasicAuthPassword: "test-password", CORSOrigin: "*",
	}
	log := platform.NewLogger(io.Discard)
	marker := func(code int) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
	}
	store := emptyLogs{}
	return newMux(cfg, log, Slices{
		Webhook: marker(http.StatusAccepted),
		Ingest:  marker(http.StatusCreated),
		Logs:    logs.NewAPI(store, logs.NewHub(store, log), log),
	})
}

func TestRoutes(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		auth   bool
		want   int
		cors   bool
	}{
		{"health check", http.MethodGet, "/healthz", false, http.StatusOK, false},
		{"webhook needs no basic auth", http.MethodPost, "/webhooks/webfuse", false, http.StatusAccepted, false},
		{"ingest preflight", http.MethodOptions, "/v1/events", false, http.StatusNoContent, true},
		{"ingest", http.MethodPost, "/v1/events", false, http.StatusCreated, true},
		{"dashboard without auth", http.MethodGet, "/v1/events", false, http.StatusUnauthorized, false},
		{"stream without auth", http.MethodGet, "/v1/events/stream", false, http.StatusUnauthorized, false},
		{"facets without auth", http.MethodGet, "/v1/events/facets", false, http.StatusUnauthorized, false},
		{"auth check without auth", http.MethodGet, "/v1/auth", false, http.StatusUnauthorized, false},
		{"auth check with auth", http.MethodGet, "/v1/auth", true, http.StatusNoContent, false},
		{"sessions with auth", http.MethodGet, "/v1/sessions", true, http.StatusOK, false},
		{"wrong method", http.MethodDelete, "/v1/events", false, http.StatusMethodNotAllowed, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given the route table with stand-in slices and a cross-origin request
			h := testMux()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Origin", "https://extensions.example")
			if tc.method == http.MethodOptions {
				req.Header.Set("Access-Control-Request-Method", http.MethodPost)
			}
			if tc.auth {
				req.SetBasicAuth("nosey", "test-password")
			}
			rec := httptest.NewRecorder()

			// ⚡ When the request is served
			h.ServeHTTP(rec, req)

			// ✅ Then it reaches the documented handler, behind basic auth only on the dashboard routes
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin") != ""; got != tc.cors {
				t.Errorf("CORS header present = %v, want %v", got, tc.cors)
			}
		})
	}
}
