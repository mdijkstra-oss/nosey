package ingest_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"reflect"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
)

var quietLog = slog.New(slog.DiscardHandler)

var now = time.Date(2026, 12, 3, 12, 0, 1, 0, time.UTC)

type fakeStore struct {
	known    map[string]bool
	started  map[string]time.Time
	ended    map[string]time.Time
	inserted []ingest.Record
}

// SessionStart gives a known session a start one minute before now unless started sets one.
func (f *fakeStore) SessionStart(_ context.Context, id string) (time.Time, bool, error) {
	if !f.known[id] {
		return time.Time{}, false, nil
	}
	if t, ok := f.started[id]; ok {
		return t, true, nil
	}
	return now.Add(-time.Minute), true, nil
}

func (f *fakeStore) Insert(_ context.Context, rec ingest.Record) error {
	f.inserted = append(f.inserted, rec)
	return nil
}

// The events the extension logs (ARCHITECTURE.md, Events).
const (
	navigation = `{"id":"7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11","kind":"navigation","at":"2026-12-03T12:00:00.000Z","url":"https://Shop.example.com/checkout/42?step=2#pay"}`

	// No query and no fragment, so redaction leaves them as they are.
	validNavigation = `{"id":"7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11","kind":"navigation","at":"2026-12-03T12:00:00.000Z","url":"https://shop.example.com/checkout"}`
	validForm       = `{"id":"0c7b0a8e-5d3e-4c47-8f0a-6b0a3d9f1e22","kind":"form_submitted","at":"2026-12-03T12:00:00.120Z","url":"https://shop.example.com/checkout","form":{"id":"checkout","name":"checkout","action":"https://shop.example.com/pay","method":"post","field_count":7}}`

	formWithSecretAction = `{"id":"0c7b0a8e-5d3e-4c47-8f0a-6b0a3d9f1e22","kind":"form_submitted","at":"2026-12-03T12:00:00.500Z","url":"https://shop.example.com/checkout","form":{"id":"checkout","action":"https://shop.example.com/pay?card=4111#x","method":"post","field_count":7}}`
)

func jsonEqual(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}
