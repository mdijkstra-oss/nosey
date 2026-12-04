package ingest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
)

type fakeStore struct {
	known    map[string]bool
	started  map[string]time.Time
	ended    map[string]time.Time
	inserted []ingest.Record
}

// Session gives a known session a start one minute before now unless started sets one.
func (f *fakeStore) Session(_ context.Context, id string) (ingest.Session, bool, error) {
	if !f.known[id] {
		return ingest.Session{}, false, nil
	}
	s := ingest.Session{ID: id, StartedAt: now.Add(-time.Minute)}
	if t, ok := f.started[id]; ok {
		s.StartedAt = t
	}
	if t, ok := f.ended[id]; ok {
		s.EndedAt = &t
	}
	return s, true, nil
}

func (f *fakeStore) SessionStart(ctx context.Context, id string) (time.Time, bool, error) {
	s, ok, err := f.Session(ctx, id)
	return s.StartedAt, ok, err
}

func (f *fakeStore) Insert(_ context.Context, rec ingest.Record) error {
	f.inserted = append(f.inserted, rec)
	return nil
}

var now = time.Date(2026, 12, 3, 12, 0, 1, 0, time.UTC)

var generous = ingest.Rate{PerSecond: 100, Burst: 100}

func ingestAPI(t *testing.T, store ingest.Store, perIP, perSession ingest.Rate) humatest.TestAPI {
	t.Helper()
	h, err := ingest.NewWithStore(store, ingest.Config{
		SensitivePaths: sensitive,
		CORSOrigin:     "https://extensions.example",
		PerIP:          perIP,
		PerSession:     perSession,
		Now:            func() time.Time { return now },
	}, quietLog)
	if err != nil {
		t.Fatal(err)
	}
	api := newTestAPI(t)
	h.Register(api)
	return api
}

const navigation = `{"id":"7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11","kind":"navigation","at":"2026-12-03T12:00:00.000Z","url":"https://Shop.example.com/checkout/42?step=2#pay"}`

const formSubmitted = `{"id":"0c7b0a8e-5d3e-4c47-8f0a-6b0a3d9f1e22","kind":"form_submitted","at":"2026-12-03T12:00:00.500Z",
"url":"https://shop.example.com/checkout","form":{"id":"checkout","action":"https://shop.example.com/pay?card=4111#x","method":"post","field_count":7}}`

// sentNow is X-Sent-At from an extension whose clock matches now.
const sentNow = "X-Sent-At: 2026-12-03T12:00:01.000Z"

// postEvent sends an ingest request from one client address, as the gateway
// reports it. headers are "Name: value" strings and override the defaults.
func postEvent(api humatest.TestAPI, body, session string, headers ...string) *httptest.ResponseRecorder {
	args := []any{"Content-Type: application/json", ingest.ClientIPHeader + ": 192.0.2.10", sentNow}
	if session != "" {
		args = append(args, "X-Session-Id: "+session)
	}
	for _, h := range headers {
		args = append(args, h)
	}
	args = append(args, strings.NewReader(body))
	return api.Post("/v1/events", args...)
}

func TestHandlerStoresRedactedNavigation(t *testing.T) {
	// 📦 Given a live session
	store := &fakeStore{known: map[string]bool{"sLive": true}}
	api := ingestAPI(t, store, generous, generous)
	want := ingest.Location{Host: "shop.example.com", Path: "/checkout/42", PathPattern: "/checkout/:id", Sensitive: true}

	// ⚡ When the extension posts a navigation with a query and a fragment
	rec := postEvent(api, navigation, "sLive")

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
	store := &fakeStore{known: map[string]bool{"sLive": true}}
	api := ingestAPI(t, store, generous, generous)

	// ⚡ When the extension posts a form submit whose action holds a value
	rec := postEvent(api, formSubmitted, "sLive")

	// ✅ Then the stored action keeps the query key only
	if rec.Code != http.StatusCreated || len(store.inserted) != 1 {
		t.Fatalf("status %d, inserted %d", rec.Code, len(store.inserted))
	}
	if f, _ := store.inserted[0].Payload.Detail.(ingest.FormSubmitted); f.Form.Action == nil || *f.Form.Action != "https://shop.example.com/pay?card" {
		t.Errorf("detail = %+v", store.inserted[0].Payload.Detail)
	}
}

func TestHandlerRefusals(t *testing.T) {
	cases := []struct {
		name        string
		body        string
		session     string
		contentType string
		want        int
	}{
		{"no session header", navigation, "", "application/json", http.StatusUnauthorized},
		{"unknown session", navigation, "sNope", "application/json", http.StatusUnauthorized},
		{"session older than MaxSessionAge", navigation, "sOld", "application/json", http.StatusUnauthorized},
		{"text/plain body", navigation, "sLive", "text/plain", http.StatusUnsupportedMediaType},
		{"invalid body", `{"kind":"click"}`, "sLive", "application/json", http.StatusUnprocessableEntity},
		{"not JSON", `{"kind":`, "sLive", "application/json", http.StatusBadRequest},
		{"too large", `{"pad":"` + strings.Repeat("a", ingest.MaxBodyBytes) + `"}`, "sLive", "application/json", http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given a live session and a live one that started more than MaxSessionAge ago
			store := &fakeStore{
				known:   map[string]bool{"sLive": true, "sOld": true},
				started: map[string]time.Time{"sOld": now.Add(-ingest.MaxSessionAge - time.Second)},
			}
			api := ingestAPI(t, store, generous, generous)

			// ⚡ When the request is served
			rec := postEvent(api, tc.body, tc.session, "Content-Type: "+tc.contentType)

			// ✅ Then it gets the documented status as problem details, and nothing is stored
			if rec.Code != tc.want {
				t.Errorf("status %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Errorf("content type %q", ct)
			}
			if len(store.inserted) != 0 {
				t.Errorf("stored %d rows", len(store.inserted))
			}
		})
	}
}

// The bodies the extension sends (ARCHITECTURE.md, Events). No query and no
// fragment, so redaction leaves them as they are.
const (
	validNavigation = `{"id":"7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11","kind":"navigation","at":"2026-12-03T12:00:00.000Z","url":"https://shop.example.com/checkout"}`
	validForm       = `{"id":"0c7b0a8e-5d3e-4c47-8f0a-6b0a3d9f1e22","kind":"form_submitted","at":"2026-12-03T12:00:00.120Z","url":"https://shop.example.com/checkout","form":{"id":"checkout","name":"checkout","action":"https://shop.example.com/pay","method":"post","field_count":7}}`
)

func TestHandlerStoresTheBodyAsSent(t *testing.T) {
	for _, body := range []string{validNavigation, validForm} {
		t.Run(body[:60], func(t *testing.T) {
			// 📦 Given a live session
			store := &fakeStore{known: map[string]bool{"sLive": true}}
			api := ingestAPI(t, store, generous, generous)

			// ⚡ When the extension posts a valid body
			rec := postEvent(api, body, "sLive")
			if rec.Code != http.StatusCreated || len(store.inserted) != 1 {
				t.Fatalf("status %d, inserted %d: %s", rec.Code, len(store.inserted), rec.Body.String())
			}
			stored, err := json.Marshal(store.inserted[0].Payload)
			if err != nil {
				t.Fatal(err)
			}

			// ✅ Then the stored payload is the same JSON
			if !jsonEqual(stored, []byte(body)) {
				t.Errorf("stored %s, want %s", stored, body)
			}
		})
	}
}

func jsonEqual(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// TestHandlerRefusesBadBodies holds the ingest rules of BACKEND.md (Ingest
// body). Go is the only runtime check of the wire format.
func TestHandlerRefusesBadBodies(t *testing.T) {
	nav := func(old, next string) string { return strings.Replace(validNavigation, old, next, 1) }
	form := func(old, next string) string { return strings.Replace(validForm, old, next, 1) }
	cases := map[string]struct {
		body string
		want int
	}{
		"unknown field":               {nav(`"url"`, `"extra":1,"url"`), http.StatusUnprocessableEntity},
		"unknown form field":          {form(`"field_count"`, `"value":"secret","field_count"`), http.StatusUnprocessableEntity},
		"unknown kind":                {nav(`"navigation"`, `"click"`), http.StatusUnprocessableEntity},
		"id not a uuid":               {nav(`"7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11"`, `"not-a-uuid"`), http.StatusUnprocessableEntity},
		"missing id":                  {nav(`"id":"7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11",`, ``), http.StatusUnprocessableEntity},
		"missing url":                 {nav(`,"url":"https://shop.example.com/checkout"`, ``), http.StatusUnprocessableEntity},
		"time without millis":         {nav(`.000Z`, `Z`), http.StatusUnprocessableEntity},
		"time with micros":            {nav(`.000Z`, `.000000Z`), http.StatusUnprocessableEntity},
		"time with an offset":         {nav(`.000Z`, `.000+01:00`), http.StatusUnprocessableEntity},
		"relative url":                {nav(`https://shop.example.com/checkout`, `/checkout`), http.StatusUnprocessableEntity},
		"javascript url":              {nav(`https://shop.example.com/checkout`, `javascript:alert(1)`), http.StatusUnprocessableEntity},
		"url over 2048 characters":    {nav(`/checkout`, `/`+strings.Repeat("a", 2048)), http.StatusUnprocessableEntity},
		"navigation with form":        {nav(`"}`, `","form":{"method":"post","field_count":1}}`), http.StatusUnprocessableEntity},
		"form_submitted without form": {form(`,"form":{"id":"checkout","name":"checkout","action":"https://shop.example.com/pay","method":"post","field_count":7}`, ``), http.StatusUnprocessableEntity},
		"form method put":             {form(`"post"`, `"put"`), http.StatusUnprocessableEntity},
		"form without field_count":    {form(`,"field_count":7`, ``), http.StatusUnprocessableEntity},
		"field_count over 500":        {form(`"field_count":7`, `"field_count":501`), http.StatusUnprocessableEntity},
		"form id over 256":            {form(`"id":"checkout"`, `"id":"`+strings.Repeat("a", 257)+`"`), http.StatusUnprocessableEntity},
		"javascript form action":      {form(`https://shop.example.com/pay`, `javascript:alert(document.cookie)`), http.StatusUnprocessableEntity},
		"data form action":            {form(`https://shop.example.com/pay`, `data:text/html,x`), http.StatusUnprocessableEntity},
		"two JSON values":             {validNavigation + validNavigation, http.StatusBadRequest},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// 📦 Given a live session
			store := &fakeStore{known: map[string]bool{"sLive": true}}
			api := ingestAPI(t, store, generous, generous)

			// ⚡ When the extension posts a body that breaks one rule
			rec := postEvent(api, tc.body, "sLive")

			// ✅ Then it is refused and nothing is stored
			if rec.Code != tc.want {
				t.Errorf("status %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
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
	api := ingestAPI(t, store, ingest.Rate{PerSecond: 0.001, Burst: 2}, generous)

	// ⚡ When one address sends three requests
	var codes []int
	for range 3 {
		codes = append(codes, postEvent(api, navigation, "sNope").Code)
	}

	// ✅ Then the third is refused with 429
	if codes[0] != http.StatusUnauthorized || codes[1] != http.StatusUnauthorized || codes[2] != http.StatusTooManyRequests {
		t.Errorf("codes = %v", codes)
	}
}

func TestHandlerRateLimitsOnTheClientHeaderOnly(t *testing.T) {
	// 📦 Given a per-IP burst of 1
	api := ingestAPI(t, &fakeStore{}, ingest.Rate{PerSecond: 0.001, Burst: 1}, generous)
	client := func(ip string) string { return ingest.ClientIPHeader + ": " + ip }

	// ⚡ When one client sends twice with a new X-Forwarded-For each time, and a second client reuses the first X-Forwarded-For
	codes := []int{
		postEvent(api, navigation, "sNope", client("203.0.113.9"), "X-Forwarded-For: 198.51.100.1").Code,
		postEvent(api, navigation, "sNope", client("203.0.113.9"), "X-Forwarded-For: 198.51.100.2").Code,
		postEvent(api, navigation, "sNope", client("198.51.100.7"), "X-Forwarded-For: 198.51.100.1").Code,
	}

	// ✅ Then only the client header counts: the first client is refused, the second client is not
	if codes[0] != http.StatusUnauthorized || codes[1] != http.StatusTooManyRequests || codes[2] != http.StatusUnauthorized {
		t.Errorf("codes = %v", codes)
	}
}

func TestHandlerRequestsWithoutClientHeaderShareOneBucket(t *testing.T) {
	// 📦 Given a per-IP burst of 1 and requests without the client header, as with go run and no gateway
	api := ingestAPI(t, &fakeStore{}, ingest.Rate{PerSecond: 0.001, Burst: 1}, generous)

	// ⚡ When two are sent
	codes := []int{
		postEvent(api, navigation, "sNope", ingest.ClientIPHeader+": ").Code,
		postEvent(api, navigation, "sNope", ingest.ClientIPHeader+": ").Code,
	}

	// ✅ Then they count against one key, so the second is refused
	if codes[0] != http.StatusUnauthorized || codes[1] != http.StatusTooManyRequests {
		t.Errorf("codes = %v", codes)
	}
}

func TestHandlerSendsNoRateLimitHeaders(t *testing.T) {
	// 📦 Given a per-IP burst of 1
	api := ingestAPI(t, &fakeStore{}, ingest.Rate{PerSecond: 0.001, Burst: 1}, generous)

	// ⚡ When one request passes the limit and the next is refused
	recs := []*httptest.ResponseRecorder{postEvent(api, navigation, "sNope"), postEvent(api, navigation, "sNope")}

	// ✅ Then neither response holds a rate limit header, so no address is echoed
	for i, rec := range recs {
		for name := range rec.Header() {
			if strings.HasPrefix(name, "X-Rate-Limit-") || strings.HasPrefix(name, "Ratelimit-") {
				t.Errorf("response %d has %s", i, name)
			}
		}
	}
}

func TestHandlerRateLimitsPerSession(t *testing.T) {
	// 📦 Given a per-session burst of 1 and one live session
	store := &fakeStore{known: map[string]bool{"sLive": true}}
	api := ingestAPI(t, store, generous, ingest.Rate{PerSecond: 0.001, Burst: 1})

	// ⚡ When two client addresses post to the session
	codes := []int{
		postEvent(api, navigation, "sLive", ingest.ClientIPHeader+": 203.0.113.1").Code,
		postEvent(api, formSubmitted, "sLive", ingest.ClientIPHeader+": 198.51.100.2").Code,
	}

	// ✅ Then the second is refused with 429
	if codes[0] != http.StatusCreated || codes[1] != http.StatusTooManyRequests {
		t.Errorf("codes = %v", codes)
	}
}

func TestHandlerAcceptsHTTPAndRelativeFormActions(t *testing.T) {
	for _, action := range []string{"http://shop.example.com/pay", "/pay?card=4111", "pay", "//shop.example.com/pay"} {
		t.Run(action, func(t *testing.T) {
			// 📦 Given a live session and a form submit with this action
			store := &fakeStore{known: map[string]bool{"sLive": true}}
			api := ingestAPI(t, store, generous, generous)
			body := strings.Replace(formSubmitted, "https://shop.example.com/pay?card=4111#x", action, 1)

			// ⚡ When it is posted
			rec := postEvent(api, body, "sLive")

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
		known:   map[string]bool{"sLive": true},
		started: map[string]time.Time{"sLive": now.Add(-ingest.MaxSessionAge + time.Second)},
	}
	api := ingestAPI(t, store, generous, generous)

	// ⚡ When an event is posted
	rec := postEvent(api, navigation, "sLive")

	// ✅ Then it is stored
	if rec.Code != http.StatusCreated {
		t.Errorf("status %d", rec.Code)
	}
}

func TestCORS(t *testing.T) {
	cases := []struct {
		name    string
		method  string
		origin  string
		headers []string
		want    map[string]string
		status  int
	}{
		{"preflight from the allowed origin", http.MethodOptions, "https://extensions.example",
			[]string{"Access-Control-Request-Method: POST", "Access-Control-Request-Headers: content-type,x-sent-at,x-session-id"},
			map[string]string{
				"Access-Control-Allow-Origin":  "https://extensions.example",
				"Access-Control-Allow-Methods": "POST",
				"Access-Control-Allow-Headers": "content-type,x-sent-at,x-session-id",
				"Access-Control-Max-Age":       "600",
			}, http.StatusNoContent},
		{"preflight from another origin", http.MethodOptions, "https://evil.example",
			[]string{"Access-Control-Request-Method: POST"},
			map[string]string{"Access-Control-Allow-Origin": "", "Access-Control-Allow-Methods": ""}, http.StatusNoContent},
		{"options without a preflight header", http.MethodOptions, "https://extensions.example", nil,
			map[string]string{}, http.StatusNoContent},
		{"post from the allowed origin", http.MethodPost, "https://extensions.example", []string{"Content-Type: application/json"},
			map[string]string{"Access-Control-Allow-Origin": "https://extensions.example"}, http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given the ingest routes and a cross-origin request without a session
			api := ingestAPI(t, &fakeStore{}, generous, generous)
			args := []any{"Origin: " + tc.origin}
			for _, h := range tc.headers {
				args = append(args, h)
			}

			// ⚡ When the request is served
			rec := api.Do(tc.method, "/v1/events", args...)

			// ✅ Then it gets the documented status and CORS headers, and never a credentials header
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			for k, v := range tc.want {
				if got := rec.Header().Get(k); got != v {
					t.Errorf("%s = %q, want %q", k, got, v)
				}
			}
			if rec.Header().Get("Access-Control-Allow-Credentials") != "" {
				t.Error("credentials header set")
			}
		})
	}
}

func TestHandlerRefusesBadSentAt(t *testing.T) {
	cases := map[string]string{
		"missing":                 "X-Sent-At: ",
		"over 1 minute before at": "X-Sent-At: 2026-12-03T11:58:59.999Z",
		"over MaxSessionAge":      "X-Sent-At: 2026-12-04T12:00:00.001Z",
		"without millis":          "X-Sent-At: 2026-12-03T12:00:01Z",
	}
	for name, header := range cases {
		t.Run(name, func(t *testing.T) {
			// 📦 Given a live session
			store := &fakeStore{known: map[string]bool{"sLive": true}}
			api := ingestAPI(t, store, generous, generous)

			// ⚡ When an event comes with a bad X-Sent-At
			rec := postEvent(api, validNavigation, "sLive", header)

			// ✅ Then it gets 422 and nothing is stored
			if rec.Code != http.StatusUnprocessableEntity || len(store.inserted) != 0 {
				t.Errorf("status %d, stored %d: %s", rec.Code, len(store.inserted), rec.Body.String())
			}
		})
	}
}

func TestHandlerPutsTheEventOnTheServerClock(t *testing.T) {
	cases := map[string]struct {
		at, sentAt   string
		wantOccurred time.Time
	}{
		"extension clock one hour ahead": {"2026-12-03T13:00:00.000Z", "2026-12-03T13:00:01.000Z", now.Add(-time.Second)},
		"ten minutes in the queue":       {"2026-12-03T11:50:01.000Z", "2026-12-03T12:00:01.000Z", now.Add(-10 * time.Minute)},
		"before the session start":       {"2026-12-03T10:00:01.000Z", "2026-12-03T12:00:01.000Z", now.Add(-time.Hour)},
		"clock stepped back 30 seconds":  {"2026-12-03T12:00:31.000Z", "2026-12-03T12:00:01.000Z", now},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// 📦 Given a session that started one hour ago
			store := &fakeStore{known: map[string]bool{"sLive": true}, started: map[string]time.Time{"sLive": now.Add(-time.Hour)}}
			api := ingestAPI(t, store, generous, generous)
			body := strings.Replace(validNavigation, "2026-12-03T12:00:00.000Z", tc.at, 1)

			// ⚡ When the extension posts an event
			rec := postEvent(api, body, "sLive", "X-Sent-At: "+tc.sentAt)

			// ✅ Then occurred_at is the server time minus the age, kept inside the session
			if rec.Code != http.StatusCreated || len(store.inserted) != 1 {
				t.Fatalf("status %d, stored %d: %s", rec.Code, len(store.inserted), rec.Body.String())
			}
			if r := store.inserted[0]; !r.OccurredAt.Equal(tc.wantOccurred) || !r.ReceivedAt.Equal(now) {
				t.Errorf("occurred %v, received %v, want %v and %v", r.OccurredAt, r.ReceivedAt, tc.wantOccurred, now)
			}
		})
	}
}

func TestHandlerStoresAQueuedEventOfAnEndedSession(t *testing.T) {
	cases := map[string]struct {
		sentAt       string
		wantOccurred time.Time
	}{
		"captured before the end": {"2026-12-03T12:10:00.000Z", now.Add(-10 * time.Minute)},
		"computed after the end":  {sentNow[len("X-Sent-At: "):], now.Add(-5 * time.Minute)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// 📦 Given a session that started one hour ago and ended five minutes ago
			store := &fakeStore{
				known:   map[string]bool{"sEnded": true},
				started: map[string]time.Time{"sEnded": now.Add(-time.Hour)},
				ended:   map[string]time.Time{"sEnded": now.Add(-5 * time.Minute)},
			}
			api := ingestAPI(t, store, generous, generous)

			// ⚡ When an event arrives that the extension queued
			rec := postEvent(api, validNavigation, "sEnded", "X-Sent-At: "+tc.sentAt)

			// ✅ Then it is stored at its own time, but no later than the session end
			if rec.Code != http.StatusCreated || len(store.inserted) != 1 {
				t.Fatalf("status %d, stored %d: %s", rec.Code, len(store.inserted), rec.Body.String())
			}
			if got := store.inserted[0].OccurredAt; !got.Equal(tc.wantOccurred) {
				t.Errorf("occurred %v, want %v", got, tc.wantOccurred)
			}
		})
	}
}
