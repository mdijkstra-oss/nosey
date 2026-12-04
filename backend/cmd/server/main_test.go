package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/caarlos0/env/v11"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mdijkstra-oss/nosey/backend/internal/dashboard"
	"github.com/mdijkstra-oss/nosey/backend/internal/health"
	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
	"github.com/mdijkstra-oss/nosey/backend/internal/webhook"
)

// testRouter builds the slices as main does. The pool never connects: no
// request in these tests gets past the checks in front of the store.
func testRouter(t *testing.T) http.Handler {
	t.Helper()
	return newRouter(slog.New(slog.DiscardHandler), false, testFeatures(t)...)
}

func testFeatures(t *testing.T) []feature {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	cfg, err := env.ParseAsWithOptions[config](env.Options{Environment: required})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ingestSlice, err := ingest.New(pool, cfg.ingestConfig(), log)
	if err != nil {
		t.Fatal(err)
	}
	return []feature{
		health.New(),
		webhook.New(pool, recordEvents(ingestSlice), []byte(cfg.WebhookSecret), log),
		ingestSlice,
		dashboard.New(pool, dashboard.Config{}, log),
	}
}

func TestRoutes(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		want   int
		cors   bool
	}{
		{"health check", http.MethodGet, "/healthz", http.StatusOK, false},
		{"webhook checks its signature", http.MethodPost, "/webhooks/webfuse", http.StatusUnauthorized, false},
		{"ingest preflight", http.MethodOptions, "/v1/events", http.StatusNoContent, true},
		{"ingest checks the session", http.MethodPost, "/v1/events", http.StatusUnauthorized, true},
		{"dashboard reads its query, with no login", http.MethodGet, "/v1/sessions?limit=0", http.StatusUnprocessableEntity, false},
		{"no login route", http.MethodGet, "/v1/auth", http.StatusNotFound, false},
		{"wrong method", http.MethodDelete, "/v1/events", http.StatusMethodNotAllowed, false},
		{"no OpenAPI document", http.MethodGet, "/openapi.json", http.StatusNotFound, false},
		{"no docs page", http.MethodGet, "/docs", http.StatusNotFound, false},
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
			rec := httptest.NewRecorder()

			// ⚡ When the request is served
			h.ServeHTTP(rec, req)

			// ✅ Then it reaches the documented handler, with CORS on ingest only and no login asked
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin") != ""; got != tc.cors {
				t.Errorf("CORS header present = %v, want %v", got, tc.cors)
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != "" {
				t.Errorf("WWW-Authenticate = %q, want none", got)
			}
		})
	}
}

func TestErrorsAreProblemDetailsWithoutSchemaLinks(t *testing.T) {
	// 📦 Given the route table
	h := testRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/v1/sessions?limit=0", nil)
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
	"DATABASE_URL":           "postgres://app",
	"DATABASE_OWNER_URL":     "postgres://owner",
	"WEBFUSE_WEBHOOK_SECRET": "test-secret",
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
	for _, name := range []string{"DATABASE_URL", "DATABASE_OWNER_URL"} {
		if !strings.Contains(msg, name) {
			t.Errorf("error %q does not name %s", msg, name)
		}
	}
	if strings.Contains(msg, "test-secret-value") || strings.Contains(msg, "WEBFUSE_WEBHOOK_SECRET") {
		t.Errorf("error %q mentions the set secret", msg)
	}
}
