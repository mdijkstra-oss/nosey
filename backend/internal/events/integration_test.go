package events_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/events"
	"github.com/mdijkstra-oss/nosey/backend/internal/pgtest"
)

func pgRecorder(t *testing.T, db *pgtest.DB) *events.Recorder {
	t.Helper()
	return events.New(db.App)
}

func TestRecordReportsASessionWithoutARow(t *testing.T) {
	// 📦 Given no session row
	db := pgtest.Open(t)
	h := pgRecorder(t, db)

	// ⚡ When an entry is recorded for it
	err := h.Record(context.Background(), entry(validNavigation, pgtest.UniqueID("s-none-")), created)

	// ✅ Then it reports an unknown session
	if !errors.Is(err, events.ErrUnknownSession) {
		t.Errorf("err %v", err)
	}
}
