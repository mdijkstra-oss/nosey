package ingest_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

type fakeStore struct {
	live     map[string]bool
	started  map[string]time.Time
	inserted []ingest.Record
}

// LiveSession gives a live session a start one minute before now unless started sets one.
func (f *fakeStore) LiveSession(_ context.Context, id string) (time.Time, bool, error) {
	if !f.live[id] {
		return time.Time{}, false, nil
	}
	if s, ok := f.started[id]; ok {
		return s, true, nil
	}
	return now.Add(-time.Minute), true, nil
}

func (f *fakeStore) Insert(_ context.Context, rec ingest.Record) error {
	f.inserted = append(f.inserted, rec)
	return nil
}

var now = time.Date(2026, 12, 3, 12, 0, 1, 0, time.UTC)

func newHandler(store ingest.Store, opts ...ingest.Option) http.Handler {
	opts = append([]ingest.Option{ingest.WithClock(func() time.Time { return now })}, opts...)
	return ingest.NewHandler(store, sensitive, platform.NewLogger(io.Discard), opts...)
}

const navigation = `{"id":"7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11","kind":"navigation","at":"2026-12-03T12:00:00.000Z","url":"https://Shop.example.com/checkout/42?step=2#pay"}`

const formSubmitted = `{"id":"0c7b0a8e-5d3e-4c47-8f0a-6b0a3d9f1e22","kind":"form_submitted","at":"2026-12-03T12:00:00.500Z",
"url":"https://shop.example.com/checkout","form":{"id":"checkout","action":"https://shop.example.com/pay?card=4111#x","method":"post","field_count":7}}`

func ingestRequest(body, session string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/v1/events", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if session != "" {
		req.Header.Set("X-Session-Id", session)
	}
	req.RemoteAddr = "203.0.113.1:1234"
	return req
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHandlerStoresRedactedNavigation(t *testing.T) {
	// 📦 Given a live session
	store := &fakeStore{live: map[string]bool{"sLive": true}}
	h := newHandler(store)
	want := ingest.Location{Host: "shop.example.com", Path: "/checkout/42", PathPattern: "/checkout/:id", Sensitive: true}

	// ⚡ When the extension posts a navigation with a query and a fragment
	rec := serve(h, ingestRequest(navigation, "sLive"))

	// ✅ Then it gets 201 and the stored row is located and redacted
	if rec.Code != http.StatusCreated || rec.Body.Len() != 0 {
		t.Fatalf("status %d body %q", rec.Code, rec.Body.String())
	}
	if len(store.inserted) != 1 {
		t.Fatalf("inserted %d", len(store.inserted))
	}
	if r := store.inserted[0]; r.SessionID != "sLive" || r.Payload.URL != "https://Shop.example.com/checkout/42?step" {
		t.Errorf("record = %+v", r)
	}
	if loc := store.inserted[0].Location; loc != want {
		t.Errorf("location = %+v, want %+v", loc, want)
	}
}

func TestHandlerRedactsFormAction(t *testing.T) {
	// 📦 Given a live session
	store := &fakeStore{live: map[string]bool{"sLive": true}}
	h := newHandler(store)

	// ⚡ When the extension posts a form submit whose action holds a value
	rec := serve(h, ingestRequest(formSubmitted, "sLive"))

	// ✅ Then the stored action keeps the query key only
	if rec.Code != http.StatusCreated || len(store.inserted) != 1 {
		t.Fatalf("status %d, inserted %d", rec.Code, len(store.inserted))
	}
	if got := *store.inserted[0].Payload.Form.Action; got != "https://shop.example.com/pay?card" {
		t.Errorf("action = %q", got)
	}
}

func TestHandlerRefusals(t *testing.T) {
	cases := []struct {
		name        string
		body        string
		session     string
		contentType string
		want        int
		code        string
	}{
		{"no session header", navigation, "", "application/json", http.StatusUnauthorized, "unknown_session"},
		{"unknown session", navigation, "sNope", "application/json", http.StatusUnauthorized, "unknown_session"},
		{"ended session", navigation, "sEnded", "application/json", http.StatusUnauthorized, "unknown_session"},
		{"session older than MaxSessionAge", navigation, "sOld", "application/json", http.StatusUnauthorized, "unknown_session"},
		{"javascript form action", strings.Replace(formSubmitted, "https://shop.example.com/pay?card=4111#x", "javascript:alert(1)", 1), "sLive", "application/json", http.StatusBadRequest, "invalid_body"},
		{"data form action", strings.Replace(formSubmitted, "https://shop.example.com/pay?card=4111#x", "data:text/html,x", 1), "sLive", "application/json", http.StatusBadRequest, "invalid_body"},
		{"text/plain body", navigation, "sLive", "text/plain", http.StatusUnsupportedMediaType, "unsupported_media_type"},
		{"invalid body", `{"kind":"click"}`, "sLive", "application/json", http.StatusBadRequest, "invalid_body"},
		{"too large", `{"pad":"` + strings.Repeat("a", ingest.MaxBodyBytes) + `"}`, "sLive", "application/json", http.StatusRequestEntityTooLarge, "body_too_large"},
		{"clock skew", strings.Replace(navigation, "2026-12-03T12:00:00.000Z", "2026-12-03T11:54:00.000Z", 1), "sLive", "application/json", http.StatusBadRequest, "clock_skew"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given a live session, an ended one, and a live one that started more than MaxSessionAge ago
			store := &fakeStore{
				live:    map[string]bool{"sLive": true, "sEnded": false, "sOld": true},
				started: map[string]time.Time{"sOld": now.Add(-ingest.MaxSessionAge - time.Second)},
			}
			h := newHandler(store)
			req := ingestRequest(tc.body, tc.session)
			req.Header.Set("Content-Type", tc.contentType)

			// ⚡ When the request is served
			rec := serve(h, req)

			// ✅ Then it gets the documented status and error code, and nothing is stored
			if rec.Code != tc.want || rec.Body.String() != `{"error":"`+tc.code+`"}` {
				t.Errorf("got %d %s, want %d %s", rec.Code, rec.Body.String(), tc.want, tc.code)
			}
			if len(store.inserted) != 0 {
				t.Errorf("stored %d rows", len(store.inserted))
			}
		})
	}
}

func TestHandlerRateLimitsPerIPBeforeTheSessionLookup(t *testing.T) {
	// 📦 Given a per-IP burst of 2 and an unknown session
	store := &fakeStore{}
	h := newHandler(store, ingest.WithLimits(platform.NewKeyedLimiter(0.001, 2), platform.NewKeyedLimiter(100, 100)))

	// ⚡ When one address sends three requests
	var codes []int
	for range 3 {
		codes = append(codes, serve(h, ingestRequest(navigation, "sNope")).Code)
	}

	// ✅ Then the third is refused with 429
	if codes[0] != http.StatusUnauthorized || codes[1] != http.StatusUnauthorized || codes[2] != http.StatusTooManyRequests {
		t.Errorf("codes = %v", codes)
	}
}

func TestHandlerRateLimitsPerSession(t *testing.T) {
	// 📦 Given a per-session burst of 1 and two client addresses on one live session
	store := &fakeStore{live: map[string]bool{"sLive": true}}
	h := newHandler(store, ingest.WithLimits(platform.NewKeyedLimiter(100, 100), platform.NewKeyedLimiter(0.001, 1)))
	first := ingestRequest(navigation, "sLive")
	second := ingestRequest(formSubmitted, "sLive")
	second.RemoteAddr = "198.51.100.2:1"

	// ⚡ When both post to the session
	codes := []int{serve(h, first).Code, serve(h, second).Code}

	// ✅ Then the second is refused with 429
	if codes[0] != http.StatusCreated || codes[1] != http.StatusTooManyRequests {
		t.Errorf("codes = %v", codes)
	}
}

func TestHandlerAcceptsHTTPAndRelativeFormActions(t *testing.T) {
	for _, action := range []string{"http://shop.example.com/pay", "/pay?card=4111", "pay", "//shop.example.com/pay"} {
		t.Run(action, func(t *testing.T) {
			// 📦 Given a live session and a form submit with this action
			store := &fakeStore{live: map[string]bool{"sLive": true}}
			h := newHandler(store)
			body := strings.Replace(formSubmitted, "https://shop.example.com/pay?card=4111#x", action, 1)

			// ⚡ When it is posted
			rec := serve(h, ingestRequest(body, "sLive"))

			// ✅ Then it is stored
			if rec.Code != http.StatusCreated || len(store.inserted) != 1 {
				t.Errorf("status %d, inserted %d", rec.Code, len(store.inserted))
			}
		})
	}
}

func TestHandlerAcceptsASessionJustUnderMaxSessionAge(t *testing.T) {
	// 📦 Given a live session that started just under MaxSessionAge ago
	store := &fakeStore{
		live:    map[string]bool{"sLive": true},
		started: map[string]time.Time{"sLive": now.Add(-ingest.MaxSessionAge + time.Second)},
	}
	h := newHandler(store)

	// ⚡ When an event is posted
	rec := serve(h, ingestRequest(navigation, "sLive"))

	// ✅ Then it is stored
	if rec.Code != http.StatusCreated {
		t.Errorf("status %d", rec.Code)
	}
}
