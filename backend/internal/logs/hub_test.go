package logs_test

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/logs"
	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

// fakeStore serves fixed rows; only the methods the hub and the stream use do anything.
type fakeStore struct {
	logs.Store
	events   map[string]logs.Event
	sessions map[string]logs.Session
	backlog  []logs.Event
	afterArg *logs.Cursor
}

func (f *fakeStore) Event(_ context.Context, id string) (logs.Event, error) {
	e, ok := f.events[id]
	if !ok {
		return logs.Event{}, logs.ErrNotFound
	}
	return e, nil
}

func (f *fakeStore) Session(_ context.Context, id string) (logs.Session, error) {
	s, ok := f.sessions[id]
	if !ok {
		return logs.Session{}, logs.ErrNotFound
	}
	return s, nil
}

func (f *fakeStore) EventsAfter(_ context.Context, _ logs.EventFilter, c logs.Cursor, _ int) ([]logs.Event, error) {
	f.afterArg = &c
	return f.backlog, nil
}

var at = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

func event(id, session string, kind logs.Kind) logs.Event {
	return logs.Event{
		ID: id, SessionID: session, Kind: kind, OccurredAt: platform.NewTimestamp(at), ReceivedAt: platform.NewTimestamp(at),
		URL: "https://shop.example.com/cart", Host: "shop.example.com", Path: "/cart", PathPattern: "/cart",
	}
}

const (
	idA = "00000000-0000-4000-8000-00000000000a"
	idB = "00000000-0000-4000-8000-00000000000b"
)

func newFakeStore() *fakeStore {
	return &fakeStore{
		events: map[string]logs.Event{
			idA: event(idA, "s1", logs.KindNavigation),
			idB: event(idB, "s2", logs.KindNavigation),
		},
		sessions: map[string]logs.Session{
			"s1": {SessionID: "s1", SpaceID: "23", StartedAt: platform.NewTimestamp(at), Status: logs.StatusLive},
		},
	}
}

func drain(ch <-chan logs.Message) []logs.Message {
	var out []logs.Message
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
	hub := logs.NewHub(newFakeStore(), quietLog())
	s1 := hub.Subscribe(logs.EventFilter{SessionIDs: []string{"s1"}})
	all := hub.Subscribe(logs.EventFilter{})

	// ⚡ When events of s1 and s2 are notified
	hub.OnEvent(context.Background(), idA)
	hub.OnEvent(context.Background(), idB)
	gotS1, gotAll := drain(s1.Messages()), drain(all.Messages())

	// ✅ Then the filtered stream gets the s1 event only, with its cursor as id
	if len(gotS1) != 1 || len(gotAll) != 2 {
		t.Fatalf("filtered got %d, unfiltered got %d", len(gotS1), len(gotAll))
	}
	if gotS1[0].Event != "audit_event" || !strings.Contains(string(gotS1[0].Data), idA) || gotS1[0].ID == "" {
		t.Errorf("message = %+v", gotS1[0])
	}
}

func TestHubSendsSessionsToEveryStream(t *testing.T) {
	// 📦 Given a stream filtered on another session
	hub := logs.NewHub(newFakeStore(), quietLog())
	other := hub.Subscribe(logs.EventFilter{SessionIDs: []string{"s2"}})

	// ⚡ When session s1 changes
	hub.OnSession(context.Background(), "s1")
	got := drain(other.Messages())
	var sess logs.Session
	decodeErr := json.Unmarshal(firstData(got), &sess)

	// ✅ Then the stream still gets the session message, without an id
	if len(got) != 1 || got[0].Event != "session" || got[0].ID != "" {
		t.Fatalf("messages = %+v", got)
	}
	if decodeErr != nil || sess.SessionID != "s1" {
		t.Errorf("session = %+v (%v)", sess, decodeErr)
	}
}

func firstData(ms []logs.Message) []byte {
	if len(ms) == 0 {
		return nil
	}
	return ms[0].Data
}

func TestHubDropsAStreamThatFallsBehind(t *testing.T) {
	// 📦 Given a stream that reads nothing
	hub := logs.NewHub(newFakeStore(), quietLog())
	slow := hub.Subscribe(logs.EventFilter{})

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
	// 📦 Given a backlog of one row after the cursor, and a stream that starts from that cursor
	store := newFakeStore()
	store.backlog = []logs.Event{store.events[idA]}
	hub := logs.NewHub(store, quietLog())
	srv := streamServer(logs.NewAPI(store, hub, quietLog()))
	t.Cleanup(srv.Close)
	after := logs.Cursor{At: at.Add(-time.Second), Key: idB}.Encode()
	stream := openStream(t, srv, url.Values{"after": {after}}.Encode(), nil)

	// ⚡ When the backlog row is notified again and a new row arrives
	hub.OnEvent(context.Background(), idA)
	hub.OnEvent(context.Background(), idB)
	got := stream.next(2, 2*time.Second)
	extra := stream.next(1, 200*time.Millisecond)

	// ✅ Then the stream sends the backlog row once, then the new row
	if len(got) != 2 || len(extra) != 0 {
		t.Fatalf("got %d messages then %d more", len(got), len(extra))
	}
	if !strings.Contains(got[0].Data, idA) || !strings.Contains(got[1].Data, idB) {
		t.Errorf("messages = %+v", got)
	}
	if store.afterArg == nil || store.afterArg.Key != idB {
		t.Errorf("backlog started at %+v", store.afterArg)
	}
}

func TestStreamPrefersLastEventID(t *testing.T) {
	// 📦 Given both a Last-Event-ID header and an after parameter
	store := newFakeStore()
	hub := logs.NewHub(store, quietLog())
	srv := streamServer(logs.NewAPI(store, hub, quietLog()))
	t.Cleanup(srv.Close)
	lastID := logs.Cursor{At: at, Key: idA}.Encode()
	after := logs.Cursor{At: at, Key: idB}.Encode()

	// ⚡ When the browser reconnects
	openStream(t, srv, url.Values{"after": {after}}.Encode(), map[string][]string{"Last-Event-Id": {lastID}})

	// ✅ Then the backlog starts at Last-Event-ID
	if store.afterArg == nil || store.afterArg.Key != idA {
		t.Errorf("backlog started at %+v", store.afterArg)
	}
}

func TestStreamPings(t *testing.T) {
	// 📦 Given a stream with a short ping interval
	store := newFakeStore()
	hub := logs.NewHub(store, quietLog())
	srv := streamServer(logs.NewAPI(store, hub, quietLog()).WithPing(20 * time.Millisecond))
	t.Cleanup(srv.Close)
	stream := openStream(t, srv, "", nil)

	// ⚡ When nothing happens for a while
	pinged := stream.nextComment(time.Second)

	// ✅ Then a ping comment arrives
	if !pinged {
		t.Error("no ping")
	}
}
