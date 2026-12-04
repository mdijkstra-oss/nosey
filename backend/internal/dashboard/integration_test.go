package dashboard_test

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mdijkstra-oss/nosey/backend/internal/dashboard"
	"github.com/mdijkstra-oss/nosey/backend/internal/event"
	"github.com/mdijkstra-oss/nosey/backend/internal/pgtest"
	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

type seedEvent struct {
	kind      string
	offset    time.Duration
	host      string
	pattern   string
	sensitive bool
}

// browserClockLag sets the browser time of each seeded event apart from its Webfuse time.
const browserClockLag = 1300 * time.Millisecond

const insertEventSQL = `
INSERT INTO audit_events (session_id, client_event_id, kind, occurred_at, host, path, path_pattern, is_sensitive, payload)
VALUES ($1, gen_random_uuid(), $2, $3, $4, $5, $5, $6, $7::jsonb)
RETURNING id::text`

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
		fields := map[string]any{"url": "https://" + e.host + e.pattern, "at": base.Add(e.offset - browserClockLag).Format(wiretime.Layout)}
		if e.kind == "form_submitted" {
			fields["form"] = map[string]any{"method": "post", "field_count": 1}
		}
		payload, _ := json.Marshal(fields)
		var id string
		if err := db.Owner.QueryRow(context.Background(), insertEventSQL,
			session, e.kind, base.Add(e.offset), e.host, e.pattern, e.sensitive, string(payload)).Scan(&id); err != nil {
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
func allPages(ctx context.Context, store dashboard.Store, q dashboard.EventQuery) ([]string, int, error) {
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
		q.Cursor = *page.NextCursor
	}
}

func sameOrder(a, b []string) bool {
	return strings.Join(a, ",") == strings.Join(b, ",")
}

func TestEventsKeysetPagination(t *testing.T) {
	for _, order := range []dashboard.Order{dashboard.OrderAsc, dashboard.OrderDesc} {
		t.Run(string(order), func(t *testing.T) {
			// 📦 Given five events of one session
			db := pgtest.Open(t)
			ctx := context.Background()
			base := time.Now().UTC().Truncate(time.Millisecond)
			session := seedSession(t, db, "s-page-", base)
			seedEvents(t, db, session, base, fiveEvents)
			store := dashboard.NewPgStore(db.App)

			// ⚡ When the pages of two are followed to the end, and the same rows are read as one page
			filter := dashboard.EventFilter{SessionIDs: []string{session}}
			got, pages, err := allPages(ctx, store, dashboard.EventQuery{EventFilter: filter, Order: order, Limit: 2})
			if err != nil {
				t.Fatalf("pages: %v", err)
			}
			want, _, err := allPages(ctx, store, dashboard.EventQuery{EventFilter: filter, Order: order, Limit: 10})
			if err != nil {
				t.Fatalf("one page: %v", err)
			}

			// ✅ Then three pages hold every row once, in the same order as one big page
			if pages != 3 || len(got) != 5 || !sameOrder(got, want) {
				t.Errorf("pages %d, got %v, want %v", pages, got, want)
			}
			if ascending := slices.IsSorted(seqsOf(t, db, got)); ascending != (order == dashboard.OrderAsc) {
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
	store := dashboard.NewPgStore(db.App)

	// ⚡ When the newest page of each is read
	page, err := store.Events(ctx, dashboard.EventQuery{
		EventFilter: dashboard.EventFilter{SessionIDs: []string{session}}, Order: dashboard.OrderDesc, Limit: 100,
	})
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	emptyPage, err := store.Events(ctx, dashboard.EventQuery{
		EventFilter: dashboard.EventFilter{SessionIDs: []string{empty}}, Order: dashboard.OrderDesc, Limit: 100,
	})
	if err != nil {
		t.Fatalf("empty page: %v", err)
	}

	// ✅ Then both head cursors are at or past the newest row, there is no next page, and the empty page holds an empty list
	if emptyPage.Items == nil || len(emptyPage.Items) != 0 {
		t.Errorf("empty page items = %#v", emptyPage.Items)
	}
	if page.HeadCursor < newest || emptyPage.HeadCursor < newest || page.NextCursor != nil {
		t.Errorf("heads %d, %d, want at least %d; next %v", page.HeadCursor, emptyPage.HeadCursor, newest, page.NextCursor)
	}
}

func TestEventsCarryTheBrowserTimeNextToTheWebfuseTime(t *testing.T) {
	// 📦 Given one event whose browser time is browserClockLag before its Webfuse time
	db := pgtest.Open(t)
	base := time.Now().UTC().Truncate(time.Millisecond)
	session := seedSession(t, db, "s-at-", base)
	seedEvents(t, db, session, base, fiveEvents[:1])
	store := dashboard.NewPgStore(db.App)

	// ⚡ When its page is read
	page, err := store.Events(context.Background(), dashboard.EventQuery{
		EventFilter: dashboard.EventFilter{SessionIDs: []string{session}}, Order: dashboard.OrderAsc, Limit: 10,
	})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("page %+v, err %v", page.Items, err)
	}

	// ✅ Then the event holds both times, each from its own clock
	if e := page.Items[0]; !e.OccurredAt.Equal(base) || !e.At.Equal(base.Add(-browserClockLag)) {
		t.Errorf("occurred_at %v, at %v, want %v and %v", e.OccurredAt, e.At, base, base.Add(-browserClockLag))
	}
}

func facetCounts[T string | bool](values []dashboard.FacetValue[T]) map[T]int64 {
	out := map[T]int64{}
	for _, v := range values {
		out[v.Value] = v.Count
	}
	return out
}

func TestFacetsExcludeTheirOwnFilter(t *testing.T) {
	// 📦 Given five events of one session on a shop host no other test uses, and a filter on kind and host
	db := pgtest.Open(t)
	base := time.Now().UTC().Truncate(time.Millisecond)
	session := seedSession(t, db, "s-facet-", base)
	// The session facet ignores the session filter, so only this host keeps other tests' rows out of it.
	shop := pgtest.UniqueID("shop") + ".example.com"
	events := slices.Clone(fiveEvents)
	for i := range events {
		if events[i].host == "shop.example.com" {
			events[i].host = shop
		}
	}
	seedEvents(t, db, session, base, events)
	store := dashboard.NewPgStore(db.App)
	filter := dashboard.EventFilter{
		SessionIDs: []string{session},
		Kinds:      []string{"navigation"},
		Hosts:      []string{shop},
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
	if got := facetCounts(f.Host); got[shop] != 2 || got["docs.example.com"] != 2 {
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

func TestSessionsPagesNewestFirst(t *testing.T) {
	// 📦 Given three new sessions, the oldest of them ended
	db := pgtest.Open(t)
	ctx := context.Background()
	started := time.Now().UTC().Truncate(time.Millisecond)
	var ids []string
	for range 3 {
		ids = append(ids, seedSession(t, db, "s-list-", started))
	}
	db.MustExec(t, "UPDATE sessions SET ended_at = started_at + interval '1 minute' WHERE session_id = $1", ids[0])
	var newest int64
	if err := db.Owner.QueryRow(ctx, "SELECT seq FROM sessions WHERE session_id = $1", ids[2]).Scan(&newest); err != nil {
		t.Fatalf("seq of the newest session: %v", err)
	}
	store := dashboard.NewPgStore(db.App)

	// ⚡ When pages of two are read from just above the newest one until all three are seen
	// Other test packages add sessions at the same time, so their rows can sit between these three.
	var got []dashboard.Session
	var err error
	q := dashboard.SessionQuery{Cursor: newest + 1, Limit: 2}
	for range 10 {
		var page dashboard.SessionsPage
		if page, err = store.Sessions(ctx, q); err != nil {
			break
		}
		for _, s := range page.Items {
			if slices.Contains(ids, s.SessionID) {
				got = append(got, s)
			}
		}
		if page.NextCursor == nil || len(got) == 3 {
			break
		}
		q.Cursor = *page.NextCursor
	}

	// ✅ Then they come newest first with no gap, and only the oldest is ended
	if err != nil {
		t.Fatalf("sessions: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("found %d of 3 sessions", len(got))
	}
	if got[0].SessionID != ids[2] || got[1].SessionID != ids[1] || got[2].SessionID != ids[0] {
		t.Errorf("order = %s, %s, %s", got[0].SessionID, got[1].SessionID, got[2].SessionID)
	}
	if got[0].Status != dashboard.StatusLive || got[2].Status != dashboard.StatusEnded || got[2].EndedAt == nil {
		t.Errorf("statuses = %+v", got)
	}
}

// sessionOf reads one session through the store, by its page position.
func sessionOf(t *testing.T, db *pgtest.DB, store dashboard.Store, id string) dashboard.Session {
	t.Helper()
	var seq int64
	if err := db.Owner.QueryRow(context.Background(), "SELECT seq FROM sessions WHERE session_id = $1", id).Scan(&seq); err != nil {
		t.Fatalf("seq of %s: %v", id, err)
	}
	page, err := store.Sessions(context.Background(), dashboard.SessionQuery{Cursor: seq + 1, Limit: 1})
	if err != nil || len(page.Items) != 1 || page.Items[0].SessionID != id {
		t.Fatalf("session %s: %+v, %v", id, page.Items, err)
	}
	return page.Items[0]
}

func TestSessionWithoutAnEndIsStaleAfterMaxSessionAge(t *testing.T) {
	// 📦 Given two sessions without an end, started just under and just over MaxSessionAge ago
	db := pgtest.Open(t)
	store := dashboard.NewPgStore(db.App)
	now := time.Now().UTC()
	young := seedSession(t, db, "s-young-", now.Add(-event.MaxSessionAge+time.Minute))
	old := seedSession(t, db, "s-old-", now.Add(-event.MaxSessionAge-time.Minute))

	// ⚡ When both are read
	gotYoung, gotOld := sessionOf(t, db, store, young), sessionOf(t, db, store, old)

	// ✅ Then the younger one is live and the older one is stale
	if gotYoung.Status != dashboard.StatusLive || gotOld.Status != dashboard.StatusStale || gotOld.EndedAt != nil {
		t.Errorf("young %+v, old %+v", gotYoung, gotOld)
	}
}

func TestSessionsFilterOnStatus(t *testing.T) {
	// 📦 Given a live, a stale and an ended session
	db := pgtest.Open(t)
	ctx := context.Background()
	store := dashboard.NewPgStore(db.App)
	now := time.Now().UTC()
	live := seedSession(t, db, "s-status-live-", now)
	stale := seedSession(t, db, "s-status-stale-", now.Add(-event.MaxSessionAge-time.Minute))
	ended := seedSession(t, db, "s-status-ended-", now)
	db.MustExec(t, "UPDATE sessions SET ended_at = started_at + interval '1 minute' WHERE session_id = $1", ended)
	var newest int64
	if err := db.Owner.QueryRow(ctx, "SELECT seq FROM sessions WHERE session_id = $1", ended).Scan(&newest); err != nil {
		t.Fatalf("seq: %v", err)
	}

	// ⚡ When the three are read with each status filter, and with two
	found := map[string][]string{}
	for name, status := range map[string][]string{"live": {"live"}, "stale": {"stale"}, "ended": {"ended"}, "not live": {"stale", "ended"}} {
		// Limit 500 from just above the newest of the three: the other tests add few sessions in between.
		page, err := store.Sessions(ctx, dashboard.SessionQuery{Status: status, Cursor: newest + 1, Limit: 500})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, s := range page.Items {
			if slices.Contains([]string{live, stale, ended}, s.SessionID) {
				found[name] = append(found[name], s.SessionID)
			}
		}
	}

	// ✅ Then each filter gives only the sessions with that status, newest first
	for name, ids := range map[string][]string{"live": {live}, "stale": {stale}, "ended": {ended}, "not live": {ended, stale}} {
		if !slices.Equal(found[name], ids) {
			t.Errorf("%s = %v, want %v", name, found[name], ids)
		}
	}
}

func TestStreamSendsCommittedRowsAndSessionChanges(t *testing.T) {
	// 📦 Given a stream filtered on one session
	db := pgtest.Open(t)
	store := dashboard.NewPgStore(db.App)
	srv := streamServer(store, dashboard.Config{})
	t.Cleanup(srv.Close)
	base := time.Now().UTC().Truncate(time.Millisecond)
	session := seedSession(t, db, "s-sse-", base)
	other := seedSession(t, db, "s-sse-other-", base)
	head := headCursor(t, store, dashboard.EventFilter{SessionIDs: []string{session}})
	stream := openStream(t, srv, url.Values{"session_id": {session}, "after": {head}}.Encode(), nil)

	// ⚡ When a row of another session and a row of this session commit, and then the session ends
	seedEvents(t, db, other, base, fiveEvents[:1])
	ids := seedEvents(t, db, session, base, fiveEvents[1:2])
	time.Sleep(100 * time.Millisecond)
	db.MustExec(t, "UPDATE sessions SET ended_at = now(), change_seq = nextval('sessions_change_seq') WHERE session_id = $1", session)
	got := stream.nextMatching(2, 5*time.Second, func(m sseMessage) bool { return strings.Contains(m.Data, session) })

	// ✅ Then the stream gets this session's row with its seq as id, then the ended session
	if len(got) != 2 {
		t.Fatalf("messages = %+v", got)
	}
	if got[0].Event != "audit_event" || !strings.Contains(got[0].Data, ids[0]) || got[0].ID == "" {
		t.Errorf("first message = %+v", got[0])
	}
	if got[1].Event != "session" || !strings.Contains(got[1].Data, `"ended"`) || got[1].ID != "" {
		t.Errorf("second message = %+v", got[1])
	}
}

func TestStreamResumesFromHeadCursor(t *testing.T) {
	// 📦 Given one row read by a REST page, and a stream server
	db := pgtest.Open(t)
	store := dashboard.NewPgStore(db.App)
	srv := streamServer(store, dashboard.Config{})
	t.Cleanup(srv.Close)
	base := time.Now().UTC().Truncate(time.Millisecond)
	session := seedSession(t, db, "s-head-", base)
	filter := dashboard.EventFilter{SessionIDs: []string{session}}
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

	// ✅ Then the first poll sends the row already seen (the overlap) and both missed rows, in commit order
	if !sameOrder(ids, append(seen, missed...)) {
		t.Errorf("ids = %v, want %v", ids, append(seen, missed...))
	}
}

func TestStreamResumeSendsARowThatCommittedOutOfSeqOrder(t *testing.T) {
	// 📦 Given a row whose transaction draws a seq first but has not committed yet
	db := pgtest.Open(t)
	ctx := context.Background()
	store := dashboard.NewPgStore(db.App)
	srv := streamServer(store, dashboard.Config{})
	t.Cleanup(srv.Close)
	base := time.Now().UTC().Truncate(time.Millisecond)
	session := seedSession(t, db, "s-order-", base)
	slow, lateID := beginInsert(t, db, session, base)

	// ⚡ When a later row commits, the client takes its cursor, the first row commits, and the client resumes
	fast := seedEvents(t, db, session, base, fiveEvents[:1])
	page, err := store.Events(ctx, dashboard.EventQuery{EventFilter: dashboard.EventFilter{SessionIDs: []string{session}}, Order: dashboard.OrderDesc, Limit: 10})
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if err := slow.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	after := strconv.FormatInt(page.HeadCursor, 10)
	stream := openStream(t, srv, url.Values{"session_id": {session}, "after": {after}}.Encode(), nil)
	got := stream.next(2, 5*time.Second)

	// ✅ Then the client saw only the later row, and the resumed stream still sends the row that committed late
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

func seqsOf(t *testing.T, db *pgtest.DB, ids []string) []int64 {
	t.Helper()
	seqs := make([]int64, len(ids))
	for i, id := range ids {
		seqs[i] = seqOf(t, db, id)
	}
	return seqs
}

func headCursor(t *testing.T, store dashboard.Store, f dashboard.EventFilter) string {
	t.Helper()
	page, err := store.Events(context.Background(), dashboard.EventQuery{EventFilter: f, Order: dashboard.OrderDesc, Limit: 1})
	if err != nil {
		t.Fatalf("head cursor: %v", err)
	}
	return strconv.FormatInt(page.HeadCursor, 10)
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
		`{"url":"https://shop.example.com/late","at":"2026-12-03T12:00:00.000Z"}`).Scan(&id); err != nil {
		t.Fatalf("insert: %v", err)
	}
	return tx, id
}
