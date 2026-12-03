package logs

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
)

// subscriberBuffer is how far a stream may fall behind before it is dropped.
// A dropped browser reconnects with Last-Event-ID and catches up from the database.
const subscriberBuffer = 256

// Message is one SSE message. A session message has no ID, so Last-Event-ID
// stays the cursor of the last event row.
type Message struct {
	Event   string
	ID      string
	Data    []byte
	eventID string
}

// Subscription is one open stream.
type Subscription struct {
	filter  EventFilter
	ch      chan Message
	dropped chan struct{}
	once    sync.Once
}

func (s *Subscription) Messages() <-chan Message { return s.ch }
func (s *Subscription) Dropped() <-chan struct{} { return s.dropped }
func (s *Subscription) drop()                    { s.once.Do(func() { close(s.dropped) }) }

// Hub fans out NOTIFY keys to open streams. It reads each row once, not once
// per stream, and matches the filters in memory.
type Hub struct {
	store Store
	log   *slog.Logger

	mu   sync.Mutex
	subs map[*Subscription]struct{}
}

func NewHub(store Store, log *slog.Logger) *Hub {
	return &Hub{store: store, log: log, subs: make(map[*Subscription]struct{})}
}

func (h *Hub) Subscribe(f EventFilter) *Subscription {
	s := &Subscription{filter: f, ch: make(chan Message, subscriberBuffer), dropped: make(chan struct{})}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	return s
}

func (h *Hub) Unsubscribe(s *Subscription) {
	h.mu.Lock()
	delete(h.subs, s)
	h.mu.Unlock()
}

// OnEvent handles a nosey_events NOTIFY; the payload is the row id.
func (h *Hub) OnEvent(ctx context.Context, id string) {
	e, err := h.store.Event(ctx, id)
	if err != nil {
		h.readFailed(id, "event", err)
		return
	}
	msg, err := eventMessage(e)
	if err != nil {
		h.log.Error("marshal event", slog.String("error", err.Error()))
		return
	}
	h.publish(msg, func(s *Subscription) bool { return s.filter.Matches(e) })
}

// OnSession handles a nosey_sessions NOTIFY; the payload is the session id.
// Session messages go to every stream, whatever its filters.
func (h *Hub) OnSession(ctx context.Context, id string) {
	sess, err := h.store.Session(ctx, id)
	if err != nil {
		h.readFailed(id, "session", err)
		return
	}
	data, err := json.Marshal(sess)
	if err != nil {
		h.log.Error("marshal session", slog.String("error", err.Error()))
		return
	}
	h.publish(Message{Event: "session", Data: data}, func(*Subscription) bool { return true })
}

// DropAll closes every open stream. Each browser reconnects with
// Last-Event-ID, and the backlog sends what the hub could not.
func (h *Hub) DropAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		delete(h.subs, s)
		s.drop()
	}
}

func (h *Hub) publish(msg Message, match func(*Subscription) bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if !match(s) {
			continue
		}
		select {
		case s.ch <- msg:
		default:
			delete(h.subs, s)
			s.drop()
		}
	}
}

// readFailed drops every stream unless the row is gone: the row exists, so a
// stream that went on would miss it.
func (h *Hub) readFailed(id, what string, err error) {
	if errors.Is(err, ErrNotFound) {
		h.log.Warn("notify for missing row", slog.String("what", what))
		return
	}
	h.log.Error("read notified row", slog.String("what", what), slog.String("id", id), slog.String("error", err.Error()))
	h.DropAll()
}
