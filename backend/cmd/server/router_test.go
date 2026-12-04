package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
)

type failingFeature struct{}

func (failingFeature) Register(api huma.API) {
	huma.Get(api, "/fail", func(context.Context, *struct{}) (*struct{}, error) {
		return nil, errors.New("pq: relation audit_events does not exist")
	})
}

func TestServerErrorsAreLoggedNotSent(t *testing.T) {
	// 📦 Given a route whose handler returns a database error
	var logs bytes.Buffer
	h := newRouter(slog.New(slog.NewTextHandler(&logs, nil)), false, failingFeature{})
	rec := httptest.NewRecorder()

	// ⚡ When it is called
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fail", nil))

	// ✅ Then the client gets a bare 500 and the log holds the cause
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "audit_events") {
		t.Errorf("body leaks the cause: %s", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "audit_events") {
		t.Errorf("log misses the cause: %s", logs.String())
	}
}
