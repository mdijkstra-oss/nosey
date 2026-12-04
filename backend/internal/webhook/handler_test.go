package webhook_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/mdijkstra-oss/nosey/backend/internal/webhook"
)

type fakeStore struct {
	got  []webhook.Delivery
	seen map[string]bool
}

func (f *fakeStore) Apply(_ context.Context, d webhook.Delivery) (bool, error) {
	if f.seen == nil {
		f.seen = map[string]bool{}
	}
	if f.seen[d.SequenceID] {
		return false, nil
	}
	f.seen[d.SequenceID] = true
	f.got = append(f.got, d)
	return true, nil
}

func post(h http.Handler, body []byte, signature string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/webhooks/webfuse", bytes.NewReader(body))
	req.Header.Set("webhook-signature", signature)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// fakeEvents records each client log entry and answers with err.
type fakeEvents struct {
	got []recorded
	err error
}

type recorded struct {
	entry      string
	occurredAt time.Time
}

func (f *fakeEvents) Record(_ context.Context, entry []byte, occurredAt time.Time) error {
	if f.err == nil {
		f.got = append(f.got, recorded{string(entry), occurredAt})
	}
	return f.err
}

var webhookNow = time.Date(2026, 12, 4, 19, 30, 0, 0, time.UTC)

// newHandler serves the webhook route through Huma on chi, as the server does.
func newHandler(store webhook.Store) http.Handler {
	return newHandlerWithEvents(store, &fakeEvents{})
}

func newHandlerWithEvents(store webhook.Store, events *fakeEvents) http.Handler {
	router := chi.NewMux()
	api := humachi.New(router, huma.DefaultConfig("test", "1.0.0"))
	webhook.NewWithStore(store, events.Record, []byte(secret), func() time.Time { return webhookNow }, slog.New(slog.DiscardHandler)).Register(api)
	return router
}

const startedBody = `{"category":"space.session.started","created_at":"2026-12-03T12:00:00.5+00:00","sequence_id":40,
"data":{"session_id":"sTest","space_id":23,"started_at":"2026-12-03T12:00:00Z","link":"https://example/s/sTest","duration":null}}`

func TestHandlerStoresSignedGzippedStart(t *testing.T) {
	// 📦 Given a gzipped started webhook signed over the plain body, as Webfuse sends it
	store := &fakeStore{}
	h := newHandler(store)
	plain := []byte(startedBody)

	// ⚡ When it is delivered
	rec := post(h, gzipped(plain), hex.EncodeToString(sign(plain)))

	// ✅ Then it is stored with the ids as text and no end time
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if len(store.got) != 1 {
		t.Fatalf("stored %d deliveries", len(store.got))
	}
	if d := store.got[0]; d.SequenceID != "40" || d.SessionID != "sTest" || d.SpaceID != "23" || d.Ended {
		t.Errorf("delivery = %+v", d)
	}
	if started := store.got[0].StartedAt; !started.Equal(time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("started_at = %v", started)
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestHandlerStoresDocumentedFixtures(t *testing.T) {
	started := time.Date(2026, 12, 4, 10, 15, 0, 0, time.UTC)
	cases := []struct {
		fixture string
		want    webhook.Delivery
	}{
		{"space.session.started.json", webhook.Delivery{SequenceID: "40", SessionID: "s8KQw3ZrT5", SpaceID: "23", StartedAt: started}},
		{"space.session.ended.json", webhook.Delivery{SequenceID: "53", Ended: true, SessionID: "s8KQw3ZrT5", SpaceID: "23", StartedAt: started, EndedAt: started.Add(600 * time.Second)}},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			// 📦 Given a fixture with the documented fields, gzipped and signed as Webfuse sends it
			plain := readFixture(t, tc.fixture)
			store := &fakeStore{}
			h := newHandler(store)
			req := httptest.NewRequest(http.MethodPost, "/webhooks/webfuse", bytes.NewReader(gzipped(plain)))
			req.Header.Set("webhook-signature", hex.EncodeToString(sign(plain)))
			req.Header.Set("User-Agent", "webfuse-webhooks/1.0")
			rec := httptest.NewRecorder()

			// ⚡ When it is delivered
			h.ServeHTTP(rec, req)

			// ✅ Then it gets 200 and the delivery is stored
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			if len(store.got) != 1 {
				t.Fatalf("stored %d deliveries", len(store.got))
			}
			if d := store.got[0]; d.SequenceID != tc.want.SequenceID || d.Ended != tc.want.Ended || d.SessionID != tc.want.SessionID ||
				d.SpaceID != tc.want.SpaceID || !d.StartedAt.Equal(tc.want.StartedAt) || !d.EndedAt.Equal(tc.want.EndedAt) {
				t.Errorf("delivery = %+v, want %+v", d, tc.want)
			}
		})
	}
}

func TestHandlerEndedWithoutEndTimeUsesCreatedAt(t *testing.T) {
	// 📦 Given an ended webhook whose end_time is null
	store := &fakeStore{}
	h := newHandler(store)
	body := []byte(`{"category":"space.session.ended","created_at":"2026-12-03T12:10:00Z","sequence_id":"53",
"data":{"session_id":"sTest","space_id":"23","started_at":"2026-12-03T12:00:00Z","end_time":null}}`)

	// ⚡ When it is delivered
	rec := post(h, body, hex.EncodeToString(sign(body)))

	// ✅ Then the session ends at the envelope created_at
	if rec.Code != http.StatusOK || len(store.got) != 1 {
		t.Fatalf("status %d, stored %d", rec.Code, len(store.got))
	}
	if !store.got[0].Ended || !store.got[0].EndedAt.Equal(time.Date(2026, 12, 3, 12, 10, 0, 0, time.UTC)) {
		t.Errorf("delivery = %+v", store.got[0])
	}
}

func TestHandlerRefusesBadSignature(t *testing.T) {
	// 📦 Given a started webhook signed with another body
	store := &fakeStore{}
	h := newHandler(store)

	// ⚡ When it is delivered
	rec := post(h, []byte(startedBody), hex.EncodeToString(sign([]byte("{}"))))

	// ✅ Then it gets 401 and nothing is stored
	if rec.Code != http.StatusUnauthorized || len(store.got) != 0 {
		t.Errorf("status %d, stored %d", rec.Code, len(store.got))
	}
}

func TestHandlerIgnoresOtherCategories(t *testing.T) {
	// 📦 Given a signed webhook of a category nosey does not use
	store := &fakeStore{}
	h := newHandler(store)
	body := []byte(`{"category":"space.session.joined","sequence_id":7,"data":{}}`)

	// ⚡ When it is delivered
	rec := post(h, body, hex.EncodeToString(sign(body)))

	// ✅ Then it gets 200, so Webfuse does not retry, and nothing is stored
	if rec.Code != http.StatusOK || len(store.got) != 0 {
		t.Errorf("status %d, stored %d", rec.Code, len(store.got))
	}
}

func TestHandlerAnswersRepeatWith200(t *testing.T) {
	// 📦 Given a started webhook that was already delivered
	store := &fakeStore{}
	h := newHandler(store)
	body := []byte(startedBody)
	signature := hex.EncodeToString(sign(body))
	first := post(h, body, signature)

	// ⚡ When Webfuse delivers it again
	second := post(h, body, signature)

	// ✅ Then both get 200 and it is stored once
	if first.Code != http.StatusOK || second.Code != http.StatusOK || len(store.got) != 1 {
		t.Errorf("first %d, second %d, stored %d", first.Code, second.Code, len(store.got))
	}
}

func TestHandlerAnswers200ToASignedDeliveryItCannotUse(t *testing.T) {
	cases := map[string]string{
		"no session id":  `{"category":"space.session.started","sequence_id":8,"data":{"space_id":23,"started_at":"2026-12-03T12:00:00Z"}}`,
		"not JSON":       `{"category":`,
		"bad started_at": `{"category":"space.session.started","sequence_id":9,"data":{"session_id":"s","space_id":23,"started_at":12}}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			// 📦 Given a signed delivery that a retry cannot fix
			store := &fakeStore{}
			h := newHandler(store)
			body := []byte(raw)

			// ⚡ When it is delivered
			rec := post(h, body, hex.EncodeToString(sign(body)))

			// ✅ Then it gets 200, so Webfuse does not retry it, and nothing is stored
			if rec.Code != http.StatusOK || len(store.got) != 0 {
				t.Errorf("status %d, stored %d", rec.Code, len(store.got))
			}
		})
	}
}

func TestHandlerRefusesOversizedBody(t *testing.T) {
	// 📦 Given a body over 1 MiB
	store := &fakeStore{}
	h := newHandler(store)
	body := bytes.Repeat([]byte("a"), webhook.MaxBodyBytes+1)

	// ⚡ When it is delivered
	rec := post(h, body, hex.EncodeToString(sign(body)))

	// ✅ Then it gets 413
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status %d", rec.Code)
	}
}

func TestHandlerRefusesGzipBomb(t *testing.T) {
	// 📦 Given a small gzipped body that expands past 1 MiB
	store := &fakeStore{}
	h := newHandler(store)
	body := gzipped(bytes.Repeat([]byte(" "), webhook.MaxBodyBytes+1))

	// ⚡ When it is delivered
	rec := post(h, body, hex.EncodeToString(sign(body)))

	// ✅ Then it gets 400 before any signature work on the expanded body
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status %d", rec.Code)
	}
}

// clientLog is a client_log_added body as Webfuse sent it on 2026-12-04:
// data is the entry with space_id added.
func clientLog(createdAt string) []byte {
	return []byte(`{"sequence_id":3628,"created_at":"` + createdAt + `","category":"space.session.client_log_added",` +
		`"data":{"session_id":"sTest","kind":"navigation","space_id":4933}}`)
}

func TestHandlerRecordsAClientLogAtItsCreatedAt(t *testing.T) {
	// 📦 Given a signed client log
	events := &fakeEvents{}
	h := newHandlerWithEvents(&fakeStore{}, events)
	body := clientLog("2026-12-04T19:29:58.624984+00:00")
	want := time.Date(2026, 12, 4, 19, 29, 58, 624984000, time.UTC)

	// ⚡ When it is delivered
	rec := post(h, body, hex.EncodeToString(sign(body)))

	// ✅ Then it gets 200 and the entry is recorded at created_at
	if rec.Code != http.StatusOK || len(events.got) != 1 {
		t.Fatalf("status %d, recorded %d", rec.Code, len(events.got))
	}
	if got := events.got[0]; !got.occurredAt.Equal(want) || got.entry != `{"session_id":"sTest","kind":"navigation","space_id":4933}` {
		t.Errorf("recorded %+v", got)
	}
}

func TestHandlerAnswersAClientLogItCannotStore(t *testing.T) {
	cases := []struct {
		name      string
		createdAt string
		err       error
		want      int
	}{
		{"unknown session, created under an hour ago", "2026-12-04T18:30:01.000000+00:00", webhook.ErrUnknownSession, http.StatusServiceUnavailable},
		{"unknown session, created an hour ago", "2026-12-04T18:30:00.000000+00:00", webhook.ErrUnknownSession, http.StatusOK},
		{"entry breaks a rule", "2026-12-04T19:29:58.000000+00:00", fmt.Errorf("%w: url", webhook.ErrInvalidEvent), http.StatusOK},
		{"database error", "2026-12-04T19:29:58.000000+00:00", errors.New("connection reset"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given a store that answers with an error
			h := newHandlerWithEvents(&fakeStore{}, &fakeEvents{err: tc.err})
			body := clientLog(tc.createdAt)

			// ⚡ When a signed client log is delivered
			rec := post(h, body, hex.EncodeToString(sign(body)))

			// ✅ Then a retry that can succeed gets a non-2xx, and any other entry gets 200
			if rec.Code != tc.want {
				t.Errorf("status %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestHandlerDropsAClientLogWithoutCreatedAt(t *testing.T) {
	// 📦 Given a signed client log without created_at
	events := &fakeEvents{}
	h := newHandlerWithEvents(&fakeStore{}, events)
	body := []byte(`{"sequence_id":3628,"category":"space.session.client_log_added","data":{"session_id":"sTest"}}`)

	// ⚡ When it is delivered
	rec := post(h, body, hex.EncodeToString(sign(body)))

	// ✅ Then it gets 200 and nothing is recorded
	if rec.Code != http.StatusOK || len(events.got) != 0 {
		t.Errorf("status %d, recorded %d", rec.Code, len(events.got))
	}
}
