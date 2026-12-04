package ingest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
)

// The ingest boundary of the wire contract (ARCHITECTURE.md, Wire contract).
const fixtures = "../../../packages/contract/fixtures"

func fixtureFiles(t *testing.T, kind string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(fixtures, kind, "ingest.*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no %s ingest fixtures in %s (%v)", kind, fixtures, err)
	}
	return files
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func asAny(b []byte) (any, error) {
	var v any
	err := json.Unmarshal(b, &v)
	return v, err
}

// contractAPI decodes a body as ingest.Event with Huma's validation, the way
// POST /v1/events does, and keeps the decoded value.
func contractAPI(t *testing.T) (humatest.TestAPI, *ingest.Event) {
	t.Helper()
	api := newTestAPI(t)
	got := &ingest.Event{}
	huma.Register(api, huma.Operation{Method: http.MethodPost, Path: "/contract"},
		func(_ context.Context, in *struct{ Body ingest.Event }) (*struct{}, error) {
			*got = in.Body
			return nil, nil
		})
	return api, got
}

func postJSON(api humatest.TestAPI, body []byte) int {
	return api.Post("/contract", "Content-Type: application/json", strings.NewReader(string(body))).Code
}

func TestContractValidIngestFixturesRoundTrip(t *testing.T) {
	for _, path := range fixtureFiles(t, "valid") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			// 📦 Given a valid fixture
			raw := readFile(t, path)
			api, decoded := contractAPI(t)

			// ⚡ When it is decoded, validated and encoded again
			status := postJSON(api, raw)
			out, encodeErr := json.Marshal(decoded)
			want, _ := asAny(raw)
			got, _ := asAny(out)

			// ✅ Then it is accepted and the JSON is unchanged
			if status >= 300 || encodeErr != nil {
				t.Fatalf("status %d, encode: %v", status, encodeErr)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("round trip changed the fixture:\n got %s\nwant %s", out, raw)
			}
		})
	}
}

func TestContractInvalidIngestFixturesFail(t *testing.T) {
	for _, path := range fixtureFiles(t, "invalid") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			// 📦 Given an invalid fixture
			raw := readFile(t, path)
			api, _ := contractAPI(t)

			// ⚡ When it is decoded and validated
			status := postJSON(api, raw)

			// ✅ Then it is refused
			if status < 400 {
				t.Errorf("accepted an invalid fixture with %d", status)
			}
		})
	}
}

func TestDecodeRefusesMoreThanTheContractSays(t *testing.T) {
	valid := `{"id":"7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11","kind":"navigation","at":"2026-12-03T12:00:00.000Z","url":"https://a.example/"}`
	cases := map[string]string{
		"two objects":         valid + valid,
		"time without millis": strings.Replace(valid, ".000Z", "Z", 1),
		"time with an offset": strings.Replace(valid, ".000Z", ".000+01:00", 1),
		"relative url":        strings.Replace(valid, "https://a.example/", "/checkout", 1),
		"javascript url":      strings.Replace(valid, "https://a.example/", "javascript:alert(1)", 1),
		"form without field_count": `{"id":"0c7b0a8e-5d3e-4c47-8f0a-6b0a3d9f1e22","kind":"form_submitted","at":"2026-12-03T12:00:05.120Z",
"url":"https://a.example/","form":{"method":"post"}}`,
		"field_count over 500": `{"id":"0c7b0a8e-5d3e-4c47-8f0a-6b0a3d9f1e22","kind":"form_submitted","at":"2026-12-03T12:00:05.120Z",
"url":"https://a.example/","form":{"method":"post","field_count":501}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			// 📦 Given a body that breaks one rule
			api, _ := contractAPI(t)

			// ⚡ When it is decoded
			status := postJSON(api, []byte(body))

			// ✅ Then it is refused
			if status < 400 {
				t.Errorf("accepted with %d", status)
			}
		})
	}
}
