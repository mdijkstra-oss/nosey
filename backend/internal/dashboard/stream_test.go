package dashboard_test

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/dashboard"
	"github.com/mdijkstra-oss/nosey/backend/internal/event"
	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

// fakeStore serves the rows a test adds; only the methods the stream uses do anything.
// The stream reads from its own goroutine, so every access takes the lock.
type fakeStore struct {
	dashboard.Store
	mu       sync.Mutex
	events   []event.AuditEvent
	sessions []dashboard.Session
	afters   []int64
}

func (f *fakeStore) EventsAfter(_ context.Context, filter dashboard.EventFilter, after int64, limit int) ([]event.AuditEvent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.afters = append(f.afters, after)
	var out []event.AuditEvent
	for _, e := range f.events {
		inFilter := len(filter.SessionIDs) == 0 || slices.Contains(filter.SessionIDs, e.SessionID)
		if e.Seq > after && inFilter && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *fakeStore) EventHead(context.Context) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.events) == 0 {
		return 0, nil
	}
	return f.events[len(f.events)-1].Seq, nil
}

// SessionChangesAfter and LatestSessionChanges keep only the newest change of each session, as the table does.
func (f *fakeStore) SessionChangesAfter(_ context.Context, after int64, limit int) ([]dashboard.Session, error) {
	var out []dashboard.Session
	for _, s := range f.latest() {
		if s.ChangeSeq > after && len(out) < limit {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *fakeStore) LatestSessionChanges(_ context.Context, limit int) ([]dashboard.Session, error) {
	out := f.latest()
	slices.Reverse(out)
	return out[:min(limit, len(out))], nil
}

func (f *fakeStore) latest() []dashboard.Session {
	f.mu.Lock()
	defer f.mu.Unlock()
	newest := map[string]dashboard.Session{}
	for _, s := range f.sessions {
		newest[s.SessionID] = s
	}
	var out []dashboard.Session
	for _, s := range f.sessions {
		if newest[s.SessionID].ChangeSeq == s.ChangeSeq {
			out = append(out, s)
		}
	}
	return out
}

var at = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

func auditEvent(n int, session string, seq int64) event.AuditEvent {
	return event.AuditEvent{AuditBase: event.AuditBase{
		ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", n), Seq: seq, SessionID: session,
		OccurredAt: wiretime.New(at), ReceivedAt: wiretime.New(at),
		URL: "https://shop.example.com/cart", Host: "shop.example.com", Path: "/cart", PathPattern: "/cart",
	}, Detail: event.Navigation{}}
}

func session(id string, changeSeq int64, ended bool) dashboard.Session {
	s := dashboard.Session{SessionID: id, SpaceID: "23", StartedAt: wiretime.New(at), Status: dashboard.StatusLive, ChangeSeq: changeSeq}
	if ended {
		end := wiretime.New(at.Add(time.Minute))
		s.EndedAt, s.Status = &end, dashboard.StatusEnded
	}
	return s
}

func dataOf(messages []sseMessage) []string {
	var out []string
	for _, m := range messages {
		out = append(out, m.Data)
	}
	return out
}

func TestStreamSendsEachNewRowOnce(t *testing.T) {
	// 📦 Given one row before the cursor, and a stream filtered on session s1
	store := &fakeStore{}
	store.addEvents(auditEvent(1, "s1", 10))
	srv := streamServer(store, dashboard.Config{})
	t.Cleanup(srv.Close)
	stream := openStream(t, srv, url.Values{"session_id": {"s1"}, "after": {"205"}}.Encode(), nil)
	first := stream.next(1, time.Second)

	// ⚡ When a row of another session and a row of s1 commit, and the stream polls a few times
	store.addEvents(auditEvent(2, "s2", 211), auditEvent(3, "s1", 212))
	live := stream.next(1, time.Second)
	extra := stream.next(1, 200*time.Millisecond)

	// ✅ Then the first read starts ResumeOverlap before the cursor, and each s1 row comes once with its seq as id
	if starts := store.eventQueryStarts(); starts[0] != 205-dashboard.ResumeOverlap {
		t.Errorf("first read started at %d", starts[0])
	}
	if len(first) != 1 || first[0].ID != "10" || len(live) != 1 || live[0].ID != "212" || len(extra) != 0 {
		t.Errorf("first %v, live %v, extra %v", first, live, extra)
	}
}

func TestStreamSendsARowThatCommitsBelowTheNewestSeq(t *testing.T) {
	// 📦 Given a stream that sent seq 10 and 12, while seq 11 was not committed yet
	store := &fakeStore{}
	store.addEvents(auditEvent(1, "s1", 10), auditEvent(3, "s1", 12))
	srv := streamServer(store, dashboard.Config{})
	t.Cleanup(srv.Close)
	stream := openStream(t, srv, url.Values{"after": {"0"}}.Encode(), nil)
	sent := stream.next(2, time.Second)

	// ⚡ When seq 11 commits
	store.addEvents(auditEvent(2, "s1", 11))
	late := stream.next(1, time.Second)
	extra := stream.next(1, 200*time.Millisecond)

	// ✅ Then the next poll sends seq 11, and nothing is sent twice
	if len(sent) != 2 || len(late) != 1 || late[0].ID != "11" || len(extra) != 0 {
		t.Errorf("sent %v, late %v, extra %v", sent, late, extra)
	}
}

func TestStreamMovesPastRowsThatItsFilterSkips(t *testing.T) {
	// 📦 Given a stream filtered on session s1, from the start of the log
	store := &fakeStore{}
	srv := streamServer(store, dashboard.Config{})
	t.Cleanup(srv.Close)
	stream := openStream(t, srv, url.Values{"session_id": {"s1"}, "after": {"0"}}.Encode(), nil)

	// ⚡ When only another session gets a row, far ahead, and the stream polls a few times
	store.addEvents(auditEvent(1, "s2", 1000))
	got := stream.next(1, 200*time.Millisecond)
	starts := store.eventQueryStarts()

	// ✅ Then nothing is sent, and the reads now start ResumeOverlap below that row, not at the start
	if len(got) != 0 {
		t.Errorf("sent %v", got)
	}
	if last := starts[len(starts)-1]; last != 1000-dashboard.ResumeOverlap {
		t.Errorf("last read started at %d", last)
	}
}

func TestStreamPrefersLastEventID(t *testing.T) {
	// 📦 Given both a Last-Event-ID header and an after parameter
	store := &fakeStore{}
	srv := streamServer(store, dashboard.Config{})
	t.Cleanup(srv.Close)

	// ⚡ When the browser reconnects
	openStream(t, srv, url.Values{"after": {"2000"}}.Encode(), map[string][]string{"Last-Event-Id": {"1000"}})

	// ✅ Then the first read starts at Last-Event-ID
	if starts := store.eventQueryStarts(); starts[0] != 1000-dashboard.ResumeOverlap {
		t.Errorf("first read started at %d", starts[0])
	}
}

func TestStreamPings(t *testing.T) {
	// 📦 Given a stream with a short ping interval and nothing to send
	srv := streamServer(&fakeStore{}, dashboard.Config{})
	t.Cleanup(srv.Close)
	stream := openStream(t, srv, url.Values{"after": {"0"}}.Encode(), nil)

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

func TestStreamReadsInPagesUntilCaughtUp(t *testing.T) {
	// 📦 Given five rows, a page size of two and a stream from the start
	store := &fakeStore{}
	for i := range 5 {
		store.addEvents(auditEvent(i, "s1", int64(i+1)))
	}
	srv := streamServer(store, dashboard.Config{Page: 2})
	t.Cleanup(srv.Close)

	// ⚡ When the stream opens
	stream := openStream(t, srv, url.Values{"after": {"0"}}.Encode(), nil)
	got := stream.next(5, time.Second)

	// ✅ Then all five rows come in seq order with their seq as id, read in three pages
	if len(got) != 5 {
		t.Fatalf("got %d messages", len(got))
	}
	for i, m := range got {
		if m.ID != strconv.Itoa(i+1) {
			t.Errorf("message %d id = %q", i, m.ID)
		}
	}
	if starts := store.eventQueryStarts(); fmt.Sprint(starts[:3]) != "[0 2 4]" {
		t.Errorf("reads started at %v", starts)
	}
}

func TestStreamSendsEachSessionChangeToEveryStream(t *testing.T) {
	// 📦 Given a session the client loaded, and a stream filtered on another session
	store := &fakeStore{}
	store.addSessions(session("s1", 5, false))
	srv := streamServer(store, dashboard.Config{})
	t.Cleanup(srv.Close)
	stream := openStream(t, srv, url.Values{"session_id": {"s9"}, "after": {"0"}}.Encode(), nil)

	// ⚡ When a new session starts and the loaded one ends
	store.addSessions(session("s2", 6, false), session("s1", 7, true))
	got := stream.next(2, time.Second)
	extra := stream.next(1, 200*time.Millisecond)
	data := dataOf(got)

	// ✅ Then the stream sends both changes once, without an id, and not the session the client loaded
	if len(got) != 2 || len(extra) != 0 {
		t.Fatalf("got %v, extra %v", data, dataOf(extra))
	}
	if got[0].Event != "session" || got[0].ID != "" || !strings.Contains(data[0], `"s2"`) {
		t.Errorf("first = %+v", got[0])
	}
	if !strings.Contains(data[1], `"s1"`) || !strings.Contains(data[1], `"ended"`) {
		t.Errorf("second = %+v", got[1])
	}
}

func TestStreamEndsAtShutdown(t *testing.T) {
	// 📦 Given an open stream
	shutdown := make(chan struct{})
	srv := streamServer(&fakeStore{}, dashboard.Config{Shutdown: shutdown})
	t.Cleanup(srv.Close)
	stream := openStream(t, srv, url.Values{"after": {"0"}}.Encode(), nil)

	// ⚡ When the server shuts down
	close(shutdown)
	ended := endsWithin(stream, time.Second)

	// ✅ Then the response ends, so the shutdown does not wait for it
	if !ended {
		t.Error("the stream is still open")
	}
}

// endsWithin reads the stream until the server ends the response or the timeout passes.
func endsWithin(s *sseStream, timeout time.Duration) bool {
	deadline := time.After(timeout)
	for {
		select {
		case _, open := <-s.messages:
			if !open {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

func (f *fakeStore) addEvents(events ...event.AuditEvent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, events...)
	slices.SortFunc(f.events, func(a, b event.AuditEvent) int { return int(a.Seq - b.Seq) })
}

func (f *fakeStore) addSessions(sessions ...dashboard.Session) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions = append(f.sessions, sessions...)
	slices.SortFunc(f.sessions, func(a, b dashboard.Session) int { return int(a.ChangeSeq - b.ChangeSeq) })
}

func (f *fakeStore) eventQueryStarts() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.afters)
}
