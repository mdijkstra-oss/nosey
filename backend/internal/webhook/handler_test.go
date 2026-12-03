package webhook_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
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

func newHandler(store webhook.Store) http.Handler {
	return webhook.NewHandler([]byte(secret), store, platform.NewLogger(io.Discard))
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

func TestHandlerRefusesIncompleteSessionData(t *testing.T) {
	// 📦 Given a signed started webhook without a session id
	store := &fakeStore{}
	h := newHandler(store)
	body := []byte(`{"category":"space.session.started","sequence_id":8,"data":{"space_id":23,"started_at":"2026-12-03T12:00:00Z"}}`)

	// ⚡ When it is delivered
	rec := post(h, body, hex.EncodeToString(sign(body)))

	// ✅ Then it gets 400 and nothing is stored
	if rec.Code != http.StatusBadRequest || len(store.got) != 0 {
		t.Errorf("status %d, stored %d", rec.Code, len(store.got))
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
