package webhook_test

import (
	"context"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/pgtest"
	"github.com/mdijkstra-oss/nosey/backend/internal/webhook"
)

type sessionRow struct {
	SpaceID string
	Started time.Time
	Ended   *time.Time
}

func readSession(ctx context.Context, db *pgtest.DB, id string) (sessionRow, error) {
	var r sessionRow
	err := db.Owner.QueryRow(ctx,
		"SELECT space_id, started_at, ended_at FROM sessions WHERE session_id = $1", id,
	).Scan(&r.SpaceID, &r.Started, &r.Ended)
	return r, err
}

func TestPgStoreAnyOrderAndRepeatsEndInTheSameState(t *testing.T) {
	orders := map[string][]string{
		"started then ended":        {"started", "ended"},
		"ended then started":        {"ended", "started"},
		"repeats in mixed order":    {"ended", "started", "ended", "started"},
		"second ended does not win": {"started", "ended", "ended-later"},
	}
	for name, order := range orders {
		t.Run(name, func(t *testing.T) {
			// 📦 Given a fresh session id and its deliveries, each with its own sequence id
			db := pgtest.Open(t)
			ctx := context.Background()
			store := webhook.NewPgStore(db.App)
			id := pgtest.UniqueID("s-order-")
			started := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
			ended := started.Add(10 * time.Minute)
			deliveries := map[string]webhook.Delivery{
				"started":     {SequenceID: id + "-1", SessionID: id, SpaceID: "23", StartedAt: started},
				"ended":       {SequenceID: id + "-2", SessionID: id, SpaceID: "23", StartedAt: started, Ended: true, EndedAt: ended},
				"ended-later": {SequenceID: id + "-3", SessionID: id, SpaceID: "23", StartedAt: started, Ended: true, EndedAt: ended.Add(time.Hour)},
			}

			// ⚡ When they are applied in this order
			var applyErr error
			for _, key := range order {
				if _, err := store.Apply(ctx, deliveries[key]); err != nil {
					applyErr = err
				}
			}
			row, readErr := readSession(ctx, db, id)

			// ✅ Then the session has the start and the first end time
			if applyErr != nil || readErr != nil {
				t.Fatalf("apply: %v, read: %v", applyErr, readErr)
			}
			if !row.Started.Equal(started) || row.Ended == nil || !row.Ended.Equal(ended) || row.SpaceID != "23" {
				t.Errorf("row = %+v", row)
			}
		})
	}
}

func changeSeq(ctx context.Context, db *pgtest.DB, id string) (int64, error) {
	var seq int64
	err := db.Owner.QueryRow(ctx, "SELECT change_seq FROM sessions WHERE session_id = $1", id).Scan(&seq)
	return seq, err
}

func TestPgStoreEndDrawsANewChangeSeq(t *testing.T) {
	// 📦 Given a started session
	db := pgtest.Open(t)
	ctx := context.Background()
	store := webhook.NewPgStore(db.App)
	id := pgtest.UniqueID("s-change-")
	started := time.Now().UTC()
	_, startErr := store.Apply(ctx, webhook.Delivery{SequenceID: id + "-1", SessionID: id, SpaceID: "23", StartedAt: started})
	before, beforeErr := changeSeq(ctx, db, id)

	// ⚡ When the session ends
	_, endErr := store.Apply(ctx, webhook.Delivery{SequenceID: id + "-2", SessionID: id, SpaceID: "23", StartedAt: started, Ended: true, EndedAt: started.Add(time.Minute)})
	after, afterErr := changeSeq(ctx, db, id)

	// ✅ Then its change_seq is higher, so the dashboard streams send the end
	if startErr != nil || beforeErr != nil || endErr != nil || afterErr != nil {
		t.Fatalf("errors: %v, %v, %v, %v", startErr, beforeErr, endErr, afterErr)
	}
	if after <= before {
		t.Errorf("change_seq %d after the end, %d before", after, before)
	}
}

func TestPgStoreDedupesBySequenceID(t *testing.T) {
	// 📦 Given a started delivery that was applied once
	db := pgtest.Open(t)
	ctx := context.Background()
	store := webhook.NewPgStore(db.App)
	id := pgtest.UniqueID("s-dedupe-")
	d := webhook.Delivery{SequenceID: id, SessionID: id, SpaceID: "23", StartedAt: time.Now().UTC()}
	first, firstErr := store.Apply(ctx, d)

	// ⚡ When the same sequence id arrives again
	second, secondErr := store.Apply(ctx, d)

	// ✅ Then the first is applied and the repeat is not
	if firstErr != nil || secondErr != nil {
		t.Fatalf("errors: %v, %v", firstErr, secondErr)
	}
	if !first || second {
		t.Errorf("applied: first %v, second %v", first, second)
	}
}

func TestHandlerEndedWithNullEndTimeStoresCreatedAt(t *testing.T) {
	// 📦 Given the real store and an ended delivery whose end_time was null
	db := pgtest.Open(t)
	ctx := context.Background()
	store := webhook.NewPgStore(db.App)
	id := pgtest.UniqueID("s-null-end-")
	createdAt := time.Date(2026, 12, 3, 13, 0, 0, 0, time.UTC)
	body := []byte(`{"category":"space.session.ended","created_at":"2026-12-03T13:00:00Z","sequence_id":"` + id + `",
"data":{"session_id":"` + id + `","space_id":23,"started_at":"2026-12-03T12:00:00Z","end_time":null}}`)
	h := newHandler(store)

	// ⚡ When the signed delivery is posted
	rec := post(h, body, hexSign(body))
	row, err := readSession(ctx, db, id)

	// ✅ Then the session exists and ended at created_at
	if rec.Code != 200 || err != nil {
		t.Fatalf("status %d, read %v", rec.Code, err)
	}
	if row.Ended == nil || !row.Ended.Equal(createdAt) {
		t.Errorf("ended_at = %v, want %v", row.Ended, createdAt)
	}
}
