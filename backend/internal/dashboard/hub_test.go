package dashboard_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/dashboard"
	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

// fakeStore serves fixed rows; only the methods the hub and the stream use do anything.
type fakeStore struct {
	dashboard.Store
	events   map[string]dashboard.Event
	sessions map[string]dashboard.Session
	backlog  []dashboard.Event
	readErr  error
	afters   []int64
}

func (f *fakeStore) Event(_ context.Context, id string) (dashboard.Event, error) {
	if f.readErr != nil {
		return dashboard.Event{}, f.readErr
	}
	e, ok := f.events[id]
	if !ok {
		return dashboard.Event{}, dashboard.ErrNotFound
	}
	return e, nil
}

func (f *fakeStore) Session(_ context.Context, id string) (dashboard.Session, error) {
	s, ok := f.sessions[id]
	if !ok {
		return dashboard.Session{}, dashboard.ErrNotFound
	}
	return s, nil
}

// EventsAfter assumes backlog is in seq order, as the database returns it.
func (f *fakeStore) EventsAfter(_ context.Context, _ dashboard.EventFilter, after int64, limit int) ([]dashboard.Event, error) {
	f.afters = append(f.afters, after)
	var out []dashboard.Event
	for _, e := range f.backlog {
		if e.Seq > after && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, nil
}

var at = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

func event(id, session string, kind dashboard.Kind, seq int64) dashboard.Event {
	return dashboard.Event{
		ID: id, Seq: seq, SessionID: session, Kind: kind, OccurredAt: wiretime.New(at), ReceivedAt: wiretime.New(at),
		URL: "https://shop.example.com/cart", Host: "shop.example.com", Path: "/cart", PathPattern: "/cart",
	}
}

const (
	idA = "00000000-0000-4000-8000-00000000000a"
	idB = "00000000-0000-4000-8000-00000000000b"
)

func newFakeStore() *fakeStore {
	return &fakeStore{
		events: map[string]dashboard.Event{
			idA: event(idA, "s1", dashboard.KindNavigation, 10),
			idB: event(idB, "s2", dashboard.KindNavigation, 11),
		},
		sessions: map[string]dashboard.Session{
			"s1": {SessionID: "s1", SpaceID: "23", StartedAt: wiretime.New(at), Status: dashboard.StatusLive},
		},
	}
}

func drain(ch <-chan dashboard.Message) []dashboard.Message {
	var out []dashboard.Message
	for {
		select {
		case m := <-ch:
			out = append(out, m)
		default:
			return out
		}
	}
}

func TestHubSendsEventsToMatchingStreamsOnly(t *testing.T) {
	// 📦 Given one stream filtered on session s1 and one without a filter
	hub := dashboard.NewHub(newFakeStore(), quietLog())
	s1 := hub.Subscribe(dashboard.EventFilter{SessionIDs: []string{"s1"}})
	all := hub.Subscribe(dashboard.EventFilter{})

	// ⚡ When events of s1 and s2 are notified
	hub.OnEvent(context.Background(), idA)
	hub.OnEvent(context.Background(), idB)
	gotS1, gotAll := drain(s1.Messages()), drain(all.Messages())

	// ✅ Then the filtered stream gets the s1 event only, with its seq cursor as id
	if len(gotS1) != 1 || len(gotAll) != 2 {
		t.Fatalf("filtered got %d, unfiltered got %d", len(gotS1), len(gotAll))
	}
	if e, ok := gotS1[0].Data.(dashboard.Event); !ok || e.ID != idA || gotS1[0].ID != dashboard.SeqCursor(10) {
		t.Errorf("message = %+v", gotS1[0])
	}
}

func TestHubSendsSessionsToEveryStream(t *testing.T) {
	// 📦 Given a stream filtered on another session
	hub := dashboard.NewHub(newFakeStore(), quietLog())
	other := hub.Subscribe(dashboard.EventFilter{SessionIDs: []string{"s2"}})

	// ⚡ When session s1 changes
	hub.OnSession(context.Background(), "s1")
	got := drain(other.Messages())

	// ✅ Then the stream still gets the session message, without an id
	if len(got) != 1 || got[0].ID != "" {
		t.Fatalf("messages = %+v", got)
	}
	if sess, ok := got[0].Data.(dashboard.Session); !ok || sess.SessionID != "s1" {
		t.Errorf("data = %+v", got[0].Data)
	}
}

func TestHubDropsAStreamThatFallsBehind(t *testing.T) {
	// 📦 Given a stream that reads nothing
	hub := dashboard.NewHub(newFakeStore(), quietLog())
	slow := hub.Subscribe(dashboard.EventFilter{})

	// ⚡ When more events arrive than its buffer holds
	for range 300 {
		hub.OnEvent(context.Background(), idA)
	}
	dropped := false
	select {
	case <-slow.Dropped():
		dropped = true
	default:
	}

	// ✅ Then the stream is dropped, so the browser reconnects and catches up from the database
	if !dropped {
		t.Error("slow stream was not dropped")
	}
}

func TestStreamSendsBacklogThenLiveRows(t *testing.T) {
	// 📦 Given a backlog of one row, and a stream that starts from a cursor past it
	store := newFakeStore()
	store.backlog = []dashboard.Event{store.events[idA]}
	hub := dashboard.NewHub(store, quietLog())
	srv := streamServer(dashboard.NewAPI(store, hub, testLogin, quietLog()))
	t.Cleanup(srv.Close)
	stream := openStream(t, srv, url.Values{"after": {dashboard.SeqCursor(205)}}.Encode(), nil)

	// ⚡ When the backlog row is notified again and a new row arrives
	hub.OnEvent(context.Background(), idA)
	hub.OnEvent(context.Background(), idB)
	got := stream.next(2, 2*time.Second)
	extra := stream.next(1, 200*time.Millisecond)

	// ✅ Then the backlog starts ResumeOverlap before the cursor, and the stream sends the backlog row once, then the new row
	if len(got) != 2 || len(extra) != 0 {
		t.Fatalf("got %d messages then %d more", len(got), len(extra))
	}
	if !strings.Contains(got[0].Data, idA) || !strings.Contains(got[1].Data, idB) {
		t.Errorf("messages = %+v", got)
	}
	if len(store.afters) != 1 || store.afters[0] != 205-dashboard.ResumeOverlap {
		t.Errorf("backlog queries started at %v", store.afters)
	}
}

func TestStreamPrefersLastEventID(t *testing.T) {
	// 📦 Given both a Last-Event-ID header and an after parameter
	store := newFakeStore()
	hub := dashboard.NewHub(store, quietLog())
	srv := streamServer(dashboard.NewAPI(store, hub, testLogin, quietLog()))
	t.Cleanup(srv.Close)
	lastID := dashboard.SeqCursor(1000)
	after := dashboard.SeqCursor(2000)

	// ⚡ When the browser reconnects
	openStream(t, srv, url.Values{"after": {after}}.Encode(), map[string][]string{"Last-Event-Id": {lastID}})

	// ✅ Then the backlog starts at Last-Event-ID
	if len(store.afters) == 0 || store.afters[0] != 1000-dashboard.ResumeOverlap {
		t.Errorf("backlog queries started at %v", store.afters)
	}
}

func TestStreamPings(t *testing.T) {
	// 📦 Given a stream with a short ping interval and nothing to send
	store := newFakeStore()
	hub := dashboard.NewHub(store, quietLog())
	srv := streamServer(dashboard.NewAPI(store, hub, testLogin, quietLog()))
	t.Cleanup(srv.Close)
	stream := openStream(t, srv, "", nil)

	// ⚡ When nothing happens for a while
	var pings int
	for m := range stream.messages {
		if m.Comment {
			pings++
		}
		if pings == 3 {
			break
		}
	}

	// ✅ Then ping comments keep arriving
	if pings != 3 {
		t.Errorf("pings = %d", pings)
	}
}

func TestStreamSendsTheBacklogInPagesUntilCaughtUp(t *testing.T) {
	// 📦 Given a backlog of five rows, a page size of two and a stream from the start
	store := newFakeStore()
	for i := range 5 {
		id := fmt.Sprintf("00000000-0000-4000-8000-0000000001%02d", i)
		store.backlog = append(store.backlog, event(id, "s1", dashboard.KindNavigation, int64(i+1)))
	}
	hub := dashboard.NewHub(store, quietLog())
	srv := streamServer(dashboard.NewAPI(store, hub, testLogin, quietLog()).WithBacklogPage(2))
	t.Cleanup(srv.Close)
	stream := openStream(t, srv, url.Values{"after": {dashboard.SeqCursor(0)}}.Encode(), nil)

	// ⚡ When the backlog is read and a new row arrives after it
	backlog := stream.next(5, 2*time.Second)
	hub.OnEvent(context.Background(), idA)
	live := stream.next(1, 2*time.Second)

	// ✅ Then all five rows come in seq order with their seq cursor as id, then the live row
	if len(backlog) != 5 || len(live) != 1 {
		t.Fatalf("backlog %d, live %d", len(backlog), len(live))
	}
	for i, m := range backlog {
		if m.ID != dashboard.SeqCursor(int64(i+1)) {
			t.Errorf("message %d id = %q", i, m.ID)
		}
	}
	if !strings.Contains(live[0].Data, idA) {
		t.Errorf("live = %+v", live[0])
	}
	if want := []int64{0, 2, 4}; fmt.Sprint(store.afters) != fmt.Sprint(want) {
		t.Errorf("backlog queries started at %v, want %v", store.afters, want)
	}
}

func TestStreamRefusesAPageCursor(t *testing.T) {
	// 📦 Given a cursor of GET /v1/events paging, which is not a stream position
	store := newFakeStore()
	srv := streamServer(dashboard.NewAPI(store, dashboard.NewHub(store, quietLog()), testLogin, quietLog()))
	t.Cleanup(srv.Close)
	pageCursor := dashboard.Cursor{At: at, Key: idA}.Encode()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/events/stream?"+url.Values{"after": {pageCursor}}.Encode(), nil)
	req.SetBasicAuth(testLogin.User, testLogin.Password)

	// ⚡ When a stream starts from it
	resp, err := srv.Client().Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}

	// ✅ Then it gets 422
	if err != nil || resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("resp %v, err %v", resp, err)
	}
}

func dropped(s *dashboard.Subscription) bool {
	select {
	case <-s.Dropped():
		return true
	default:
		return false
	}
}

func TestHubDropAllDropsEveryStream(t *testing.T) {
	// 📦 Given two open streams
	hub := dashboard.NewHub(newFakeStore(), quietLog())
	a, b := hub.Subscribe(dashboard.EventFilter{}), hub.Subscribe(dashboard.EventFilter{SessionIDs: []string{"s1"}})

	// ⚡ When the LISTEN connection comes back after a loss
	hub.DropAll()
	hub.OnEvent(context.Background(), idA)

	// ✅ Then both streams are dropped and get no more messages
	if !dropped(a) || !dropped(b) {
		t.Errorf("dropped: %v, %v", dropped(a), dropped(b))
	}
	if n := len(drain(a.Messages())) + len(drain(b.Messages())); n != 0 {
		t.Errorf("%d messages after drop", n)
	}
}

func TestHubDropsEveryStreamWhenARowReadFails(t *testing.T) {
	// 📦 Given an open stream and a database that fails the read
	store := newFakeStore()
	store.readErr = errors.New("connection reset")
	hub := dashboard.NewHub(store, quietLog())
	s := hub.Subscribe(dashboard.EventFilter{})

	// ⚡ When a row is notified
	hub.OnEvent(context.Background(), idA)

	// ✅ Then the stream is dropped, so the browser reconnects and the backlog sends the row
	if !dropped(s) {
		t.Error("stream was not dropped")
	}
}

func TestHubKeepsStreamsWhenANotifiedRowIsMissing(t *testing.T) {
	// 📦 Given an open stream
	hub := dashboard.NewHub(newFakeStore(), quietLog())
	s := hub.Subscribe(dashboard.EventFilter{})

	// ⚡ When a row that does not exist is notified
	hub.OnEvent(context.Background(), "00000000-0000-4000-8000-0000000000ff")

	// ✅ Then the stream stays open
	if dropped(s) {
		t.Error("stream was dropped")
	}
}
