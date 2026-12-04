package ingest_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
)

// created is the webhook created_at of the entries below.
var created = now.Add(-2 * time.Second)

// entry is a client log entry as the webhook data holds it: the key event,
// the session id from the extension and the space id from Webfuse.
func entry(event, session string) []byte {
	return []byte(strings.Replace(event, "{", `{"session_id":"`+session+`","space_id":4933,`, 1))
}

func recorder(t *testing.T, store *fakeStore) *ingest.Handler {
	t.Helper()
	h, err := ingest.NewWithStore(store, ingest.Config{SensitivePaths: sensitive, Now: func() time.Time { return now }}, quietLog)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestRecordStoresTheEntryAtItsWebhookTime(t *testing.T) {
	// 📦 Given a known session and an entry whose URL holds a query and a fragment
	store := &fakeStore{known: map[string]bool{"sLive": true}}
	h := recorder(t, store)
	want := ingest.Location{Host: "shop.example.com", Path: "/checkout/42", PathPattern: "/checkout/:id", Sensitive: true}

	// ⚡ When the entry is recorded
	err := h.Record(context.Background(), entry(navigation, "sLive"), created)

	// ✅ Then one redacted row is stored at the webhook time, received now
	if err != nil || len(store.inserted) != 1 {
		t.Fatalf("err %v, stored %d", err, len(store.inserted))
	}
	if r := store.inserted[0]; r.SessionID != "sLive" || !r.OccurredAt.Equal(created) || !r.ReceivedAt.Equal(now) || r.Location != want {
		t.Errorf("record = %+v", r)
	}
	if u := store.inserted[0].Payload.URL; u != "https://Shop.example.com/checkout/42?step" {
		t.Errorf("url = %s", u)
	}
}

func TestRecordRedactsTheFormAction(t *testing.T) {
	// 📦 Given a known session
	store := &fakeStore{known: map[string]bool{"sLive": true}}
	h := recorder(t, store)

	// ⚡ When a form submit whose action holds a value is recorded
	err := h.Record(context.Background(), entry(formWithSecretAction, "sLive"), created)

	// ✅ Then the stored action keeps the query key only
	if err != nil || len(store.inserted) != 1 {
		t.Fatalf("err %v, stored %d", err, len(store.inserted))
	}
	if f, _ := store.inserted[0].Payload.Detail.(ingest.FormSubmitted); f.Form.Action == nil || *f.Form.Action != "https://shop.example.com/pay?card" {
		t.Errorf("detail = %+v", store.inserted[0].Payload.Detail)
	}
}

func TestRecordKeepsTheEventAsSent(t *testing.T) {
	for _, body := range []string{validNavigation, validForm} {
		t.Run(body[:60], func(t *testing.T) {
			// 📦 Given a known session
			store := &fakeStore{known: map[string]bool{"sLive": true}}
			h := recorder(t, store)

			// ⚡ When a valid entry is recorded
			err := h.Record(context.Background(), entry(body, "sLive"), created)
			if err != nil || len(store.inserted) != 1 {
				t.Fatalf("err %v, stored %d", err, len(store.inserted))
			}
			stored, err := json.Marshal(store.inserted[0].Payload)
			if err != nil {
				t.Fatal(err)
			}

			// ✅ Then the stored payload is the event without the session and space ids
			if !jsonEqual(stored, []byte(body)) {
				t.Errorf("stored %s, want %s", stored, body)
			}
		})
	}
}

func TestRecordStoresAnEntryOfAnEndedSession(t *testing.T) {
	// 📦 Given a session that ended before the retry of its last entry arrives
	store := &fakeStore{known: map[string]bool{"sEnded": true}, ended: map[string]time.Time{"sEnded": now.Add(-time.Minute)}}
	h := recorder(t, store)

	// ⚡ When the entry is recorded
	err := h.Record(context.Background(), entry(validNavigation, "sEnded"), now.Add(-2*time.Minute))

	// ✅ Then it is stored
	if err != nil || len(store.inserted) != 1 {
		t.Errorf("err %v, stored %d", err, len(store.inserted))
	}
}

func TestRecordReportsAnUnknownSession(t *testing.T) {
	// 📦 Given no session
	store := &fakeStore{}
	h := recorder(t, store)

	// ⚡ When an entry is recorded
	err := h.Record(context.Background(), entry(validNavigation, "sNope"), created)

	// ✅ Then it reports an unknown session and stores nothing
	if !errors.Is(err, ingest.ErrUnknownSession) || len(store.inserted) != 0 {
		t.Errorf("err %v, stored %d", err, len(store.inserted))
	}
}

func TestRecordRefusesEntriesThatBreakARule(t *testing.T) {
	nav := func(old, next string) []byte { return entry(strings.Replace(validNavigation, old, next, 1), "sLive") }
	form := func(old, next string) []byte { return entry(strings.Replace(validForm, old, next, 1), "sLive") }
	cases := map[string][]byte{
		"not JSON":                    []byte(`{"kind":`),
		"no session id":               []byte(validNavigation),
		"session id over 256":         entry(validNavigation, strings.Repeat("s", 257)),
		"unknown field":               nav(`"url"`, `"extra":1,"url"`),
		"unknown form field":          form(`"field_count"`, `"value":"secret","field_count"`),
		"unknown kind":                nav(`"navigation"`, `"click"`),
		"id not a uuid":               nav(`"7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11"`, `"not-a-uuid"`),
		"time without millis":         nav(`.000Z`, `Z`),
		"relative url":                nav(`https://shop.example.com/checkout`, `/checkout`),
		"javascript url":              nav(`https://shop.example.com/checkout`, `javascript:alert(1)`),
		"url over 2048 characters":    nav(`/checkout`, `/`+strings.Repeat("a", 2048)),
		"form_submitted without form": form(`,"form":{"id":"checkout","name":"checkout","action":"https://shop.example.com/pay","method":"post","field_count":7}`, ``),
		"form method put":             form(`"post"`, `"put"`),
		"field_count over 500":        form(`"field_count":7`, `"field_count":501`),
		"javascript form action":      form(`https://shop.example.com/pay`, `javascript:alert(document.cookie)`),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			// 📦 Given a known session
			store := &fakeStore{known: map[string]bool{"sLive": true}}
			h := recorder(t, store)

			var invalid *ingest.InvalidError

			// ⚡ When an entry that breaks one rule is recorded
			err := h.Record(context.Background(), raw, created)

			// ✅ Then it is refused as invalid and nothing is stored
			if !errors.As(err, &invalid) || len(store.inserted) != 0 {
				t.Errorf("err %v, stored %d", err, len(store.inserted))
			}
		})
	}
}

func TestRecordRefusesAnEntryOverMaxSessionAgeAfterTheStart(t *testing.T) {
	// 📦 Given a session that started more than MaxSessionAge before the entry
	store := &fakeStore{known: map[string]bool{"sOld": true}, started: map[string]time.Time{"sOld": created.Add(-ingest.MaxSessionAge - time.Second)}}
	h := recorder(t, store)

	var invalid *ingest.InvalidError

	// ⚡ When the entry is recorded
	err := h.Record(context.Background(), entry(validNavigation, "sOld"), created)

	// ✅ Then it is refused as invalid
	if !errors.As(err, &invalid) || len(store.inserted) != 0 {
		t.Errorf("err %v, stored %d", err, len(store.inserted))
	}
}
