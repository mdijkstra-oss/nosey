package dashboard_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/dashboard"
)

// The dashboard boundary of the wire contract (ARCHITECTURE.md, Wire contract).
// The backend produces these shapes; the test builds the Go response types from
// each fixture, marshals them and compares, and checks that Validate refuses
// the invalid fixtures.
const fixtures = "../../../packages/contract/fixtures"

type validator interface{ Validate() error }

func decodeAs[T validator](b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var v T
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("data after the JSON value")
	}
	return v, v.Validate()
}

var decoders = map[string]func([]byte) (any, error){
	"dashboard.sessions_page": decodeAs[dashboard.SessionsPage],
	"dashboard.events_page":   decodeAs[dashboard.EventsPage],
	"dashboard.facets":        decodeAs[dashboard.Facets],
	"dashboard.sse_session":   decodeAs[dashboard.Session],
}

// variant maps "dashboard.events_page.bad_kind.json" to "dashboard.events_page".
func variant(path string) string {
	parts := strings.Split(strings.TrimSuffix(filepath.Base(path), ".json"), ".")
	return parts[0] + "." + parts[1]
}

func dashboardFixtures(t *testing.T, kind string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(fixtures, kind, "dashboard.*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no %s dashboard fixtures in %s (%v)", kind, fixtures, err)
	}
	return files
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustDecoder(t *testing.T, path string) func([]byte) (any, error) {
	t.Helper()
	d, ok := decoders[variant(path)]
	if !ok {
		t.Fatalf("no Go type for variant %s", variant(path))
	}
	return d
}

func TestContractValidDashboardFixturesRoundTrip(t *testing.T) {
	for _, path := range dashboardFixtures(t, "valid") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			// 📦 Given a valid fixture and the Go type of its variant
			raw := mustRead(t, path)
			decode := mustDecoder(t, path)

			// ⚡ When the Go value is built from it and marshalled again
			v, decodeErr := decode(raw)
			out, encodeErr := json.Marshal(v)
			var want, got any
			_ = json.Unmarshal(raw, &want)
			_ = json.Unmarshal(out, &got)

			// ✅ Then the Go output equals the fixture
			if decodeErr != nil || encodeErr != nil {
				t.Fatalf("decode: %v, encode: %v", decodeErr, encodeErr)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Go output differs from the fixture:\n got %s\nwant %s", out, raw)
			}
		})
	}
}

func TestContractInvalidDashboardFixturesFail(t *testing.T) {
	for _, path := range dashboardFixtures(t, "invalid") {
		t.Run(filepath.Base(path), func(t *testing.T) {
			// 📦 Given an invalid fixture and the Go type of its variant
			raw := mustRead(t, path)
			decode := mustDecoder(t, path)

			// ⚡ When it is decoded and validated
			_, err := decode(raw)

			// ✅ Then it is refused
			if err == nil {
				t.Error("accepted an invalid fixture")
			}
		})
	}
}
