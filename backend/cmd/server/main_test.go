package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caarlos0/env/v11"

	"github.com/mdijkstra-oss/nosey/backend/internal/dashboard"
	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
	"github.com/mdijkstra-oss/nosey/backend/internal/webhook"
)

type noSessions struct{}

func (noSessions) LiveSession(context.Context, string) (time.Time, bool, error) {
	return time.Time{}, false, nil
}
func (noSessions) Insert(context.Context, ingest.Record) error { return nil }

type noDeliveries struct{}

func (noDeliveries) Apply(context.Context, webhook.Delivery) (bool, error) { return true, nil }

type emptyLog struct{ dashboard.Store }

func (emptyLog) Sessions(context.Context, dashboard.SessionQuery) (dashboard.SessionsPage, error) {
	return dashboard.SessionsPage{}, nil
}

func testRouter(t *testing.T) http.Handler {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	ingestHandler, err := ingest.New(noSessions{}, ingest.Config{
		SensitivePaths: []string{"/checkout"}, CORSOrigin: "*", PerIP: ingest.PerIPRate, PerSession: ingest.PerSessionRate,
	}, log)
	if err != nil {
		t.Fatal(err)
	}
	logs := emptyLog{}
	return newRouter(log,
		webhook.New([]byte("test-secret"), noDeliveries{}, log),
		ingestHandler,
		dashboard.NewAPI(logs, dashboard.NewHub(logs, log), dashboard.Login{User: "nosey", Password: "test-password"}, log),
	)
}

func TestRoutes(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		auth   bool
		want   int
		cors   bool
		asks   bool
	}{
		{"health check", http.MethodGet, "/healthz", false, http.StatusOK, false, false},
		{"webhook checks its signature, not basic auth", http.MethodPost, "/webhooks/webfuse", false, http.StatusUnauthorized, false, false},
		{"ingest preflight", http.MethodOptions, "/v1/events", false, http.StatusNoContent, true, false},
		{"ingest checks the session, not basic auth", http.MethodPost, "/v1/events", false, http.StatusUnauthorized, true, false},
		{"events without auth", http.MethodGet, "/v1/events", false, http.StatusUnauthorized, false, true},
		{"stream without auth", http.MethodGet, "/v1/events/stream", false, http.StatusUnauthorized, false, true},
		{"facets without auth", http.MethodGet, "/v1/events/facets", false, http.StatusUnauthorized, false, true},
		{"sessions without auth", http.MethodGet, "/v1/sessions", false, http.StatusUnauthorized, false, true},
		{"auth check without auth", http.MethodGet, "/v1/auth", false, http.StatusUnauthorized, false, true},
		{"auth check with auth", http.MethodGet, "/v1/auth", true, http.StatusNoContent, false, false},
		{"sessions with auth", http.MethodGet, "/v1/sessions", true, http.StatusOK, false, false},
		{"wrong method", http.MethodDelete, "/v1/events", false, http.StatusMethodNotAllowed, false, false},
		{"no OpenAPI document", http.MethodGet, "/openapi.json", false, http.StatusNotFound, false, false},
		{"no docs page", http.MethodGet, "/docs", false, http.StatusNotFound, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given the route table and a cross-origin JSON request
			h := testRouter(t)
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
			req.Header.Set("Origin", "https://extensions.example")
			req.Header.Set("Content-Type", "application/json")
			if tc.method == http.MethodOptions {
				req.Header.Set("Access-Control-Request-Method", http.MethodPost)
			}
			if tc.auth {
				req.SetBasicAuth("nosey", "test-password")
			}
			rec := httptest.NewRecorder()

			// ⚡ When the request is served
			h.ServeHTTP(rec, req)

			// ✅ Then it reaches the documented handler, with CORS on ingest only and basic auth on the dashboard only
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin") != ""; got != tc.cors {
				t.Errorf("CORS header present = %v, want %v", got, tc.cors)
			}
			if got := rec.Header().Get("WWW-Authenticate") != ""; got != tc.asks {
				t.Errorf("WWW-Authenticate present = %v, want %v", got, tc.asks)
			}
		})
	}
}

func TestErrorsAreProblemDetailsWithoutSchemaLinks(t *testing.T) {
	// 📦 Given the route table
	h := testRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/v1/sessions?limit=0", nil)
	req.SetBasicAuth("nosey", "test-password")
	rec := httptest.NewRecorder()

	// ⚡ When a request breaks a query rule
	h.ServeHTTP(rec, req)

	// ✅ Then it gets 422 as RFC 9457 problem details, with no $schema field and no Link header
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("status %d, content type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if strings.Contains(rec.Body.String(), "$schema") || rec.Header().Get("Link") != "" {
		t.Errorf("schema link in %s / %q", rec.Body.String(), rec.Header().Get("Link"))
	}
}

var required = map[string]string{
	"DATABASE_URL":                "postgres://app",
	"DATABASE_OWNER_URL":          "postgres://owner",
	"WEBFUSE_WEBHOOK_SECRET":      "test-secret",
	"BACKEND_BASIC_AUTH_USER":     "nosey",
	"BACKEND_BASIC_AUTH_PASSWORD": "test-password",
}

func TestConfigAppliesDefaults(t *testing.T) {
	// 📦 Given only the required variables
	environment := required

	// ⚡ When the config loads
	cfg, err := env.ParseAsWithOptions[config](env.Options{Environment: environment})

	// ✅ Then the documented defaults fill the rest
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if cfg.Port != "8080" || cfg.CORSOrigin != "*" {
		t.Errorf("port %q, cors %q", cfg.Port, cfg.CORSOrigin)
	}
	if !slices.Equal(cfg.SensitivePaths, []string{"/checkout", "/billing", "/settings"}) {
		t.Errorf("sensitive paths = %v", cfg.SensitivePaths)
	}
}

func TestConfigNamesMissingVariablesOnly(t *testing.T) {
	// 📦 Given a secret is set but the other required variables are not
	environment := map[string]string{"WEBFUSE_WEBHOOK_SECRET": "test-secret-value"}

	// ⚡ When the config loads
	_, err := env.ParseAsWithOptions[config](env.Options{Environment: environment})
	msg := ""
	if err != nil {
		msg = err.Error()
	}

	// ✅ Then the error names each missing variable and never prints a value
	if err == nil {
		t.Fatal("want an error")
	}
	for _, name := range []string{"DATABASE_URL", "DATABASE_OWNER_URL", "BACKEND_BASIC_AUTH_USER", "BACKEND_BASIC_AUTH_PASSWORD"} {
		if !strings.Contains(msg, name) {
			t.Errorf("error %q does not name %s", msg, name)
		}
	}
	if strings.Contains(msg, "test-secret-value") || strings.Contains(msg, "WEBFUSE_WEBHOOK_SECRET") {
		t.Errorf("error %q mentions the set secret", msg)
	}
}
