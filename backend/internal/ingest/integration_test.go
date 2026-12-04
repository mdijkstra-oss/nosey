package ingest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
	"github.com/mdijkstra-oss/nosey/backend/internal/pgtest"
)

type storedEvent struct {
	Kind, Host, Path, Pattern string
	Sensitive                 bool
	Payload                   map[string]any
}

func TestIngestEndToEnd(t *testing.T) {
	// 📦 Given a live session in the database and the handler on the app role
	db := pgtest.Open(t)
	ctx := context.Background()
	session := pgtest.UniqueID("s-ingest-")
	db.MustExec(t, "INSERT INTO sessions (session_id, space_id, started_at) VALUES ($1, '23', now())", session)
	api := ingestAPI(t, ingest.NewPgStore(db.App), generous, generous)

	// ⚡ When the same navigation is posted twice
	first := postEvent(api, navigation, session).Code
	repeat := postEvent(api, navigation, session).Code
	var rows []storedEvent
	r, err := db.Owner.Query(ctx, `SELECT kind, host, path, path_pattern, is_sensitive, payload
		FROM audit_events WHERE session_id = $1`, session)
	if err == nil {
		for r.Next() {
			var e storedEvent
			var payload []byte
			err = r.Scan(&e.Kind, &e.Host, &e.Path, &e.Pattern, &e.Sensitive, &payload)
			_ = json.Unmarshal(payload, &e.Payload)
			rows = append(rows, e)
		}
		r.Close()
	}

	// ✅ Then both get 201 and one redacted row is stored
	if first != http.StatusCreated || repeat != http.StatusCreated {
		t.Fatalf("codes %d, %d", first, repeat)
	}
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows %d, err %v", len(rows), err)
	}
	if got := rows[0]; got.Kind != "navigation" || got.Host != "shop.example.com" || got.Path != "/checkout/42" || got.Pattern != "/checkout/:id" || !got.Sensitive {
		t.Errorf("row = %+v", got)
	}
	if url := rows[0].Payload["url"]; url != "https://Shop.example.com/checkout/42?step" {
		t.Errorf("payload url = %v", url)
	}
}

func TestIngestStoresQueuedEventOfEndedSession(t *testing.T) {
	// 📦 Given a session that ended one minute ago
	db := pgtest.Open(t)
	ctx := context.Background()
	session := pgtest.UniqueID("s-ended-")
	ended := now.Add(-time.Minute)
	db.MustExec(t, "INSERT INTO sessions (session_id, space_id, started_at, ended_at) VALUES ($1, '23', $2, $3)",
		session, now.Add(-time.Hour), ended)
	api := ingestAPI(t, ingest.NewPgStore(db.App), generous, generous)

	// ⚡ When an event that waited in the extension queue is posted for it
	rec := postEvent(api, navigation, session)
	var occurred, received time.Time
	err := db.Owner.QueryRow(ctx, "SELECT occurred_at, received_at FROM audit_events WHERE session_id = $1", session).
		Scan(&occurred, &received)

	// ✅ Then it is stored at the session end, with the server receive time
	if rec.Code != http.StatusCreated || err != nil {
		t.Fatalf("status %d, err %v: %s", rec.Code, err, rec.Body.String())
	}
	if !occurred.Equal(ended) || !received.Equal(now) {
		t.Errorf("occurred %v, received %v", occurred, received)
	}
}

func TestIngestRefusesSessionOlderThanMaxSessionAge(t *testing.T) {
	// 📦 Given a session without an ended webhook that started more than MaxSessionAge ago
	db := pgtest.Open(t)
	session := pgtest.UniqueID("s-old-")
	db.MustExec(t, "INSERT INTO sessions (session_id, space_id, started_at) VALUES ($1, '23', $2)",
		session, now.Add(-ingest.MaxSessionAge-time.Minute))
	api := ingestAPI(t, ingest.NewPgStore(db.App), generous, generous)

	// ⚡ When an event is posted for it
	rec := postEvent(api, navigation, session)

	// ✅ Then it gets 401 unknown_session
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status %d", rec.Code)
	}
}
