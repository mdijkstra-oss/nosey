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
	// 📦 Given the route table with the docs routes on
	h := newRouter(slog.New(slog.DiscardHandler), true, testFeatures(t)...)

	// ⚡ When the OpenAPI document is served
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var spec bytes.Buffer
	if err := json.Indent(&spec, rec.Body.Bytes(), "", "  "); err != nil {
		t.Fatal(err)
	}
	spec.WriteByte('\n')
	if *update {
		if err := os.WriteFile(specFile, spec.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	committed, err := os.ReadFile(specFile)
	if err != nil {
		t.Fatal(err)
	}

	// ✅ Then it equals the committed spec
	if !bytes.Equal(spec.Bytes(), committed) {
		t.Errorf("%s is out of date: run make openapi", specFile)
	}
}
