package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/events"
	"github.com/mdijkstra-oss/nosey/backend/internal/pgtest"
	"github.com/mdijkstra-oss/nosey/backend/internal/webhook"
)

const eventsSecret = "events-test-secret"

// eventsRouter wires the recorder into the webhook slice as main does.
func eventsRouter(t *testing.T, db *pgtest.DB) http.Handler {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	recorder, err := events.New(db.App, []string{"/checkout"})
	if err != nil {
		t.Fatal(err)
	}
	return newRouter(log, false, webhook.New(db.App, recordEvents(recorder), []byte(eventsSecret), log))
}

func postClientLog(h http.Handler, session string, createdAt time.Time) int {
	body := []byte(`{"sequence_id":1,"category":"space.session.client_log_added","created_at":"` +
		createdAt.Format(time.RFC3339Nano) + `","data":{"session_id":"` + session + `","space_id":4933,` +
		`"id":"7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11","kind":"navigation","at":"2026-12-03T12:00:00.000Z",` +
		`"url":"https://Shop.example.com/checkout/42?step=2#pay"}}`)
	mac := hmac.New(sha256.New, []byte(eventsSecret))
	mac.Write(body)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/webfuse", bytes.NewReader(body))
	req.Header.Set("webhook-signature", hex.EncodeToString(mac.Sum(nil)))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestClientLogBecomesOneAuditEventAtItsCreatedAt(t *testing.T) {
	// 📦 Given a started session and the webhook wired to the recorder on the app role
	db := pgtest.Open(t)
	session := pgtest.UniqueID("s-log-")
	db.MustExec(t, "INSERT INTO sessions (session_id, space_id, started_at) VALUES ($1, '4933', now() - interval '1 minute')", session)
	h := eventsRouter(t, db)
	created := time.Now().Add(-2 * time.Second).UTC().Truncate(time.Microsecond)

	// ⚡ When the same client log is delivered twice
	first, repeat := postClientLog(h, session, created), postClientLog(h, session, created)
	var count int
	var occurred time.Time
	var url, kind, host, path, pattern string
	var sensitive bool
	err := db.Owner.QueryRow(context.Background(), `
		SELECT count(*), min(occurred_at), min(payload->>'url'), min(kind), min(host), min(path), min(path_pattern), bool_and(is_sensitive)
		FROM audit_events WHERE session_id = $1`, session).
		Scan(&count, &occurred, &url, &kind, &host, &path, &pattern, &sensitive)

	// ✅ Then both get 200 and one redacted row is stored at created_at
	if first != http.StatusOK || repeat != http.StatusOK || err != nil {
		t.Fatalf("codes %d, %d, err %v", first, repeat, err)
	}
	if count != 1 || !occurred.Equal(created) || url != "https://shop.example.com/checkout/:id" {
		t.Errorf("count %d, occurred %v (want %v), url %s", count, occurred, created, url)
	}
	if kind != "navigation" || host != "shop.example.com" || path != "/checkout/:id" || pattern != "/checkout/:id" || !sensitive {
		t.Errorf("kind %s, host %s, path %s, pattern %s, sensitive %v", kind, host, path, pattern, sensitive)
	}
}

func TestClientLogOfAnEndedSessionIsStored(t *testing.T) {
	// 📦 Given a session that ended before its last client log arrives
	db := pgtest.Open(t)
	session := pgtest.UniqueID("s-ended-")
	db.MustExec(t, "INSERT INTO sessions (session_id, space_id, started_at, ended_at) VALUES ($1, '4933', now() - interval '1 hour', now() - interval '1 minute')", session)
	h := eventsRouter(t, db)

	// ⚡ When the client log arrives
	code := postClientLog(h, session, time.Now().Add(-2*time.Minute))
	var count int
	err := db.Owner.QueryRow(context.Background(), "SELECT count(*) FROM audit_events WHERE session_id = $1", session).Scan(&count)

	// ✅ Then it gets 200 and is stored
	if code != http.StatusOK || err != nil || count != 1 {
		t.Errorf("status %d, count %d, err %v", code, count, err)
	}
}

func TestClientLogOfAnUnknownSessionIsRetried(t *testing.T) {
	// 📦 Given no session row and the webhook wired to the recorder
	db := pgtest.Open(t)
	h := eventsRouter(t, db)

	// ⚡ When a fresh client log arrives for it
	code := postClientLog(h, pgtest.UniqueID("s-none-"), time.Now())

	// ✅ Then it gets 503, so Webfuse retries it
	if code != http.StatusServiceUnavailable {
		t.Errorf("status %d", code)
	}
}
