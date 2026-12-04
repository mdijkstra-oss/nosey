package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

// The committed spec is the one source of the TypeScript wire types
// (ARCHITECTURE.md, Wire contract). Run `make openapi` after a wire change.
const specFile = "../../openapi.json"

var update = flag.Bool("update", false, "write the OpenAPI document to "+specFile)

func TestOpenAPIDocumentIsCommitted(t *testing.T) {
	// 📦 Given the route table with the docs routes on, and the committed spec
	h := newRouter(slog.New(slog.DiscardHandler), true, testFeatures(t)...)
	committed, _ := os.ReadFile(specFile)

	// ⚡ When the OpenAPI document is served
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	var spec bytes.Buffer
	indentErr := json.Indent(&spec, rec.Body.Bytes(), "", "  ")
	spec.WriteByte('\n')
	var writeErr error
	if *update {
		writeErr = os.WriteFile(specFile, spec.Bytes(), 0o644)
		committed = spec.Bytes()
	}

	// ✅ Then it equals the committed spec
	if rec.Code != http.StatusOK || indentErr != nil || writeErr != nil {
		t.Fatalf("status %d, indent: %v, write: %v", rec.Code, indentErr, writeErr)
	}
	if !bytes.Equal(spec.Bytes(), committed) {
		t.Errorf("%s is out of date: run make openapi", specFile)
	}
}
