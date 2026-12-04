package ingest_test

import (
	"context"
	"encoding/json"
	"errors"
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

func pgRecorder(t *testing.T, db *pgtest.DB) *ingest.Handler {
	t.Helper()
	h, err := ingest.New(db.App, ingest.Config{SensitivePaths: sensitive, Now: func() time.Time { return now }}, quietLog)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestRecordEndToEnd(t *testing.T) {
	// 📦 Given a started session in the database and the rules on the app role
	db := pgtest.Open(t)
	ctx := context.Background()
	session := pgtest.UniqueID("s-ingest-")
	db.MustExec(t, "INSERT INTO sessions (session_id, space_id, started_at) VALUES ($1, '23', $2)", session, now.Add(-time.Minute))
	h := pgRecorder(t, db)

	// ⚡ When the same entry is recorded twice
	first := h.Record(ctx, entry(navigation, session), created)
	repeat := h.Record(ctx, entry(navigation, session), created)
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

	// ✅ Then both succeed and one redacted row is stored
	if first != nil || repeat != nil {
		t.Fatalf("errors %v, %v", first, repeat)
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

func TestRecordReportsASessionWithoutARow(t *testing.T) {
	// 📦 Given no session row
	db := pgtest.Open(t)
	h := pgRecorder(t, db)

	// ⚡ When an entry is recorded for it
	err := h.Record(context.Background(), entry(validNavigation, pgtest.UniqueID("s-none-")), created)

	// ✅ Then it reports an unknown session
	if !errors.Is(err, ingest.ErrUnknownSession) {
		t.Errorf("err %v", err)
	}
}
