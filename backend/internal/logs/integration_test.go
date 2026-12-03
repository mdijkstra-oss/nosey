package logs_test

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mdijkstra-oss/nosey/backend/internal/logs"
	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
	"github.com/mdijkstra-oss/nosey/backend/internal/platform/pgtest"
)

type seedEvent struct {
	kind      string
	offset    time.Duration
	host      string
	pattern   string
	sensitive bool
}

// insertEventSQL mirrors the ingest insert: the NOTIFY commits with the row.
const insertEventSQL = `
WITH inserted AS (
    INSERT INTO audit_events (session_id, client_event_id, kind, occurred_at, host, path, path_pattern, is_sensitive, payload)
    VALUES ($1, gen_random_uuid(), $2, $3, $4, $5, $5, $6, $7::jsonb)
    RETURNING id
)
SELECT id::text, pg_notify('nosey_events', id::text) FROM inserted`

func seedSession(t *testing.T, db *pgtest.DB, prefix string, started time.Time) string {
	t.Helper()
	id := pgtest.UniqueID(prefix)
	db.MustExec(t, "INSERT INTO sessions (session_id, space_id, started_at) VALUES ($1, '23', $2)", id, started)
	return id
}

func seedEvents(t *testing.T, db *pgtest.DB, session string, base time.Time, events []seedEvent) []string {
	t.Helper()
	var ids []string
	for _, e := range events {
		payload, _ := json.Marshal(map[string]any{"url": "https://" + e.host + e.pattern})
		if e.kind == "form_submitted" {
			payload, _ = json.Marshal(map[string]any{"url": "https://" + e.host + e.pattern, "form": map[string]any{"method": "post", "field_count": 1}})
		}
		var id string
		if err := db.Owner.QueryRow(context.Background(), insertEventSQL,
			session, e.kind, base.Add(e.offset), e.host, e.pattern, e.sensitive, string(payload)).Scan(&id, new(string)); err != nil {
			t.Fatalf("seed event: %v", err)
		}
		ids = append(ids, id)
	}
	return ids
}

var fiveEvents = []seedEvent{
	{"navigation", 0, "shop.example.com", "/cart", false},
	{"navigation", time.Second, "shop.example.com", "/checkout", true},
	{"form_submitted", 2 * time.Second, "shop.example.com", "/checkout", true},
	{"navigation", 3 * time.Second, "docs.example.com", "/user/:id", false},
	{"navigation", 3 * time.Second, "docs.example.com", "/settings", true},
}

// allPages follows next_cursor and returns the ids in the order they came.
func allPages(ctx context.Context, store *logs.PgStore, q logs.EventQuery) ([]string, int, error) {
	var ids []string
	pages := 0
	for {
		page, err := store.Events(ctx, q)
		if err != nil {
			return nil, pages, err
		}
		pages++
		for _, e := range page.Items {
			ids = append(ids, e.ID)
		}
		if page.NextCursor == nil {
			return ids, pages, nil
		}
		c, err := logs.DecodeCursor(*page.NextCursor)
		if err != nil {
			return nil, pages, err
		}
		q.Cursor = &c
	}
}

func sameOrder(a, b []string) bool {
	return strings.Join(a, ",") == strings.Join(b, ",")
}

func TestEventsKeysetPagination(t *testing.T) {
	for _, order := range []logs.Order{logs.OrderAsc, logs.OrderDesc} {
		t.Run(string(order), func(t *testing.T) {
			// 📦 Given five events of one session, two with the same time
			db := pgtest.Open(t)
			ctx := context.Background()
			base := time.Now().UTC().Truncate(time.Millisecond)
			session := seedSession(t, db, "s-page-", base)
			seedEvents(t, db, session, base, fiveEvents)
			store := logs.NewPgStore(db.App)

			// ⚡ When the pages of two are followed to the end, and the same rows are read as one page
			got, pages, pageErr := allPages(ctx, store, logs.EventQuery{
				Filter: logs.EventFilter{SessionIDs: []string{session}}, Order: order, Limit: 2,
			})
			everything, oneErr := store.Events(ctx, logs.EventQuery{Filter: logs.EventFilter{SessionIDs: []string{session}}, Order: order, Limit: 10})
			var want []string
			for _, e := range everything.Items {
				want = append(want, e.ID)
			}
			ascending := true
			for i := 1; i < len(everything.Items); i++ {
				prev, cur := everything.Items[i-1].OccurredAt.Time, everything.Items[i].OccurredAt.Time
				if cur.Before(prev) {
					ascending = false
				}
			}

			// ✅ Then three pages hold every row once, in the same order as one big page
			if pageErr != nil || oneErr != nil {
				t.Fatalf("pages: %v, one page: %v", pageErr, oneErr)
			}
			if pages != 3 || len(got) != 5 || !sameOrder(got, want) {
				t.Errorf("pages %d, got %v, want %v", pages, got, want)
			}
			if ascending != (order == logs.OrderAsc) {
				t.Errorf("order %s, ascending %v", order, ascending)
			}
		})
	}
}

func TestEventsPageHeadCursor(t *testing.T) {
	// 📦 Given two events of one session, and a session with no events
	db := pgtest.Open(t)
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Millisecond)
	session := seedSession(t, db, "s-head-", base)
	empty := seedSession(t, db, "s-head-empty-", base)
	ids := seedEvents(t, db, session, base, fiveEvents[:2])
	newest := seqOf(t, db, ids[1])
	store := logs.NewPgStore(db.App)

	// ⚡ When the newest page of each is read
	page, err := store.Events(ctx, logs.EventQuery{
		Filter: logs.EventFilter{SessionIDs: []string{session}}, Order: logs.OrderDesc, Limit: 100,
	})
	emptyPage, emptyErr := store.Events(ctx, logs.EventQuery{
		Filter: logs.EventFilter{SessionIDs: []string{empty}}, Order: logs.OrderDesc, Limit: 100,
	})
	var head, emptyHead int64
	if err == nil && page.HeadCursor != nil {
		head, err = logs.DecodeSeqCursor(*page.HeadCursor)
	}
	if emptyErr == nil && emptyPage.HeadCursor != nil {
		emptyHead, emptyErr = logs.DecodeSeqCursor(*emptyPage.HeadCursor)
	}

	// ✅ Then both head cursors are stream positions at or past the newest row, and there is no next page
	if err != nil || emptyErr != nil || page.HeadCursor == nil || emptyPage.HeadCursor == nil {
		t.Fatalf("head cursors %v, %v; errors %v, %v", page.HeadCursor, emptyPage.HeadCursor, err, emptyErr)
	}
	if head < newest || emptyHead < newest || page.NextCursor != nil {
		t.Errorf("heads %d, %d, want at least %d; next %v", head, emptyHead, newest, page.NextCursor)
	}
}

func facetCounts[T string | bool](values []logs.FacetValue[T]) map[T]int64 {
	out := map[T]int64{}
	for _, v := range values {
		out[v.Value] = v.Count
	}
	return out
}

func TestFacetsExcludeTheirOwnFilter(t *testing.T) {
	// 📦 Given five events of one session, and a filter on kind and host
	db := pgtest.Open(t)
	base := time.Now().UTC().Truncate(time.Millisecond)
	session := seedSession(t, db, "s-facet-", base)
	seedEvents(t, db, session, base, fiveEvents)
	store := logs.NewPgStore(db.App)
	filter := logs.EventFilter{
		SessionIDs: []string{session},
		Kinds:      []string{"navigation"},
		Hosts:      []string{"shop.example.com"},
	}

	// ⚡ When the facets are counted
	f, err := store.Facets(context.Background(), filter)

	// ✅ Then each facet counts with every filter except its own
	if err != nil {
		t.Fatal(err)
	}
	if got := facetCounts(f.Kind); got["navigation"] != 2 || got["form_submitted"] != 1 {
		t.Errorf("kind (host filter only) = %v", got)
	}
	if got := facetCounts(f.Host); got["shop.example.com"] != 2 || got["docs.example.com"] != 2 {
		t.Errorf("host (kind filter only) = %v", got)
	}
	if got := facetCounts(f.PathPattern); len(got) != 2 || got["/cart"] != 1 || got["/checkout"] != 1 {
		t.Errorf("path_pattern = %v", got)
	}
	if got := facetCounts(f.IsSensitive); got[true] != 1 || got[false] != 1 {
		t.Errorf("is_sensitive = %v", got)
	}
	if got := facetCounts(f.SessionID); got[session] != 2 {
		t.Errorf("session_id = %v", got[session])
	}
}

func TestSessionsPaginationAndStatus(t *testing.T) {
	// 📦 Given three sessions in a time window no other test uses, one of them ended
	db := pgtest.Open(t)
	ctx := context.Background()
	from := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(rand.N(100*365*24)) * time.Hour)
	to := from.Add(time.Hour)
	var ids []string
	for i := range 3 {
		ids = append(ids, seedSession(t, db, "s-list-", from.Add(time.Duration(i)*time.Minute+123456*time.Microsecond)))
	}
	db.MustExec(t, "UPDATE sessions SET ended_at = started_at + interval '1 minute' WHERE session_id = $1", ids[0])
	store := logs.NewPgStore(db.App)

	// ⚡ When the window is read in pages of two, and then for live sessions only
	first, err1 := store.Sessions(ctx, logs.SessionQuery{Live: true, Ended: true, From: &from, To: &to, Limit: 2})
	var second logs.SessionsPage
	var err2 error
	if err1 == nil && first.NextCursor != nil {
		c, _ := logs.DecodeCursor(*first.NextCursor)
		second, err2 = store.Sessions(ctx, logs.SessionQuery{Live: true, Ended: true, From: &from, To: &to, Cursor: &c, Limit: 2})
	}
	live, err3 := store.Sessions(ctx, logs.SessionQuery{Live: true, From: &from, To: &to, Limit: 10})
	var got []string
	for _, s := range append(first.Items, second.Items...) {
		got = append(got, s.SessionID)
	}

	// ✅ Then the pages are newest first with no gap, and the live filter hides the ended one
	if err1 != nil || err2 != nil || err3 != nil {
		t.Fatalf("errors: %v, %v, %v", err1, err2, err3)
	}
	if len(first.Items) != 2 || len(second.Items) != 1 || second.NextCursor != nil {
		t.Fatalf("pages of %d and %d", len(first.Items), len(second.Items))
	}
	if !sameOrder(got, []string{ids[2], ids[1], ids[0]}) {
		t.Errorf("order = %v", got)
	}
	if second.Items[0].Status != logs.StatusEnded || second.Items[0].EndedAt == nil {
		t.Errorf("ended session = %+v", second.Items[0])
	}
	if len(live.Items) != 2 || live.Items[0].Status != logs.StatusLive {
		t.Errorf("live = %+v", live.Items)
	}
}

func TestStreamReceivesNotifiedRows(t *testing.T) {
	// 📦 Given the LISTEN connection, the hub and a stream filtered on one session
	db := pgtest.Open(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	store := logs.NewPgStore(db.App)
	hub := logs.NewHub(store, quietLog())
	listener := platform.NewListener(db.AppURL, map[string]platform.NotifyFunc{
		"nosey_events":   hub.OnEvent,
		"nosey_sessions": hub.OnSession,
	}, quietLog())
	go listener.Run(ctx)
	<-listener.Ready()
	srv := streamServer(logs.NewAPI(store, hub, quietLog()))
	t.Cleanup(srv.Close)
	base := time.Now().UTC().Truncate(time.Millisecond)
	session := seedSession(t, db, "s-sse-", base)
	other := seedSession(t, db, "s-sse-other-", base)
	stream := openStream(t, srv, url.Values{"session_id": {session}}.Encode(), nil)

	// ⚡ When a row of another session, a row of this session and a session change are committed with NOTIFY
	seedEvents(t, db, other, base, fiveEvents[:1])
	ids := seedEvents(t, db, session, base, fiveEvents[1:2])
	db.MustExec(t, "SELECT pg_notify('nosey_sessions', $1)", session)
	got := stream.nextMatching(2, 5*time.Second, func(m sseMessage) bool { return strings.Contains(m.Data, session) })

	// ✅ Then the stream gets this session's row with its cursor as id, then the session message
	if len(got) != 2 {
		t.Fatalf("messages = %+v", got)
	}
	if got[0].Event != "audit_event" || !strings.Contains(got[0].Data, ids[0]) || got[0].ID == "" {
		t.Errorf("first message = %+v", got[0])
	}
	if got[1].Event != "session" || !strings.Contains(got[1].Data, session) || got[1].ID != "" {
		t.Errorf("second message = %+v", got[1])
	}
}

func TestStreamResumesFromHeadCursor(t *testing.T) {
	// 📦 Given one row read by a REST page, and a stream server
	db := pgtest.Open(t)
	store := logs.NewPgStore(db.App)
	hub := logs.NewHub(store, quietLog())
	srv := streamServer(logs.NewAPI(store, hub, quietLog()))
	t.Cleanup(srv.Close)
	base := time.Now().UTC().Truncate(time.Millisecond)
	session := seedSession(t, db, "s-head-", base)
	filter := logs.EventFilter{SessionIDs: []string{session}}
	seen := seedEvents(t, db, session, base, fiveEvents[:1])
	head := headCursor(t, store, filter)

	// ⚡ When two rows commit before the stream opens from head_cursor
	missed := seedEvents(t, db, session, base, fiveEvents[1:3])
	stream := openStream(t, srv, url.Values{"session_id": {session}, "after": {head}}.Encode(), nil)
	got := stream.next(3, 5*time.Second)
	var ids []string
	for _, m := range got {
		for _, id := range append(seen, missed...) {
			if strings.Contains(m.Data, id) {
				ids = append(ids, id)
			}
		}
	}

	// ✅ Then the backlog sends the row already seen (the overlap) and both missed rows, in commit order
	if !sameOrder(ids, append(seen, missed...)) {
		t.Errorf("ids = %v, want %v", ids, append(seen, missed...))
	}
}

func TestStreamResumeSendsARowThatCommittedOutOfSeqOrder(t *testing.T) {
	// 📦 Given a row whose transaction draws a seq first but has not committed yet
	db := pgtest.Open(t)
	ctx := context.Background()
	store := logs.NewPgStore(db.App)
	hub := logs.NewHub(store, quietLog())
	srv := streamServer(logs.NewAPI(store, hub, quietLog()))
	t.Cleanup(srv.Close)
	base := time.Now().UTC().Truncate(time.Millisecond)
	session := seedSession(t, db, "s-order-", base)
	slow, lateID := beginInsert(t, db, session, base)

	// ⚡ When a later row commits, the client takes its cursor, the first row commits, and the client resumes
	fast := seedEvents(t, db, session, base, fiveEvents[:1])
	page, pageErr := store.Events(ctx, logs.EventQuery{Filter: logs.EventFilter{SessionIDs: []string{session}}, Order: logs.OrderDesc, Limit: 10})
	commitErr := slow.Commit(ctx)
	after := ""
	if page.HeadCursor != nil {
		after = *page.HeadCursor
	}
	stream := openStream(t, srv, url.Values{"session_id": {session}, "after": {after}}.Encode(), nil)
	got := stream.next(2, 5*time.Second)

	// ✅ Then the client saw only the later row, and the resumed stream still sends the row that committed late
	if pageErr != nil || commitErr != nil {
		t.Fatalf("page: %v, commit: %v", pageErr, commitErr)
	}
	if len(page.Items) != 1 || page.Items[0].ID != fast[0] {
		t.Fatalf("page = %+v", page.Items)
	}
	if len(got) != 2 || !strings.Contains(got[0].Data, lateID) || !strings.Contains(got[1].Data, fast[0]) {
		t.Errorf("messages = %+v", got)
	}
}

func seqOf(t *testing.T, db *pgtest.DB, id string) int64 {
	t.Helper()
	var seq int64
	if err := db.Owner.QueryRow(context.Background(), "SELECT seq FROM audit_events WHERE id = $1", id).Scan(&seq); err != nil {
		t.Fatalf("seq of %s: %v", id, err)
	}
	return seq
}

func headCursor(t *testing.T, store *logs.PgStore, f logs.EventFilter) string {
	t.Helper()
	page, err := store.Events(context.Background(), logs.EventQuery{Filter: f, Order: logs.OrderDesc, Limit: 1})
	if err != nil || page.HeadCursor == nil {
		t.Fatalf("head cursor: %+v, %v", page, err)
	}
	return *page.HeadCursor
}

// beginInsert inserts one row in a transaction it leaves open, so the row holds
// a seq but is not visible yet. Cleanup rolls it back if the test did not commit.
func beginInsert(t *testing.T, db *pgtest.DB, session string, at time.Time) (pgx.Tx, string) {
	t.Helper()
	ctx := context.Background()
	tx, err := db.Owner.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	var id string
	if err := tx.QueryRow(ctx, insertEventSQL, session, "navigation", at, "shop.example.com", "/late", false,
		`{"url":"https://shop.example.com/late"}`).Scan(&id, new(string)); err != nil {
		t.Fatalf("insert: %v", err)
	}
	return tx, id
}
