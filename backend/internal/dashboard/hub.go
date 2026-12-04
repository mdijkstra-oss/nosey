package dashboard

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgxlisten"
)

// The NOTIFY channels. The payload is the row key only, because Postgres caps a payload at 8000 bytes.
const (
	EventsChannel   = "nosey_events"
	SessionsChannel = "nosey_sessions"
)

// ReconnectDelay is the wait before the LISTEN connection tries again.
const ReconnectDelay = 2 * time.Second

// subscriberBuffer is how far a stream may fall behind before it is dropped.
// A dropped browser reconnects with Last-Event-ID and catches up from the database.
const subscriberBuffer = 256

// Message is one SSE message. Data is an Event or a Session. A session
// message has no ID, so Last-Event-ID stays the cursor of the last event row.
type Message struct {
	ID   string
	Data any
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
// per stream, and matches the filters in memory. It closes streams instead of
// losing rows: the browser reconnects and the backlog sends what it missed.
type Hub struct {
	store Store
	log   *slog.Logger

	mu   sync.Mutex
	subs map[*Subscription]struct{}
}

func NewHub(store Store, log *slog.Logger) *Hub {
	return &Hub{store: store, log: log, subs: make(map[*Subscription]struct{})}
}

// NewListener returns the one LISTEN connection of an instance (BACKEND.md, Live updates).
func NewListener(databaseURL string, hub *Hub, log *slog.Logger) *pgxlisten.Listener {
	l := &pgxlisten.Listener{
		Connect: func(ctx context.Context) (*pgx.Conn, error) { return pgx.Connect(ctx, databaseURL) },
		LogError: func(ctx context.Context, err error) {
			log.WarnContext(ctx, "listen", slog.String("error", err.Error()))
		},
		ReconnectDelay: ReconnectDelay,
	}
	l.Handle(EventsChannel, hub)
	l.Handle(SessionsChannel, hub)
	return l
}

// HandleBacklog runs each time LISTEN is in place, also after a lost
// connection. NOTIFY messages sent while it was down are lost, so every open
// stream is closed.
func (h *Hub) HandleBacklog(_ context.Context, channel string, _ *pgx.Conn) error {
	if channel == EventsChannel {
		h.DropAll()
	}
	return nil
}

func (h *Hub) HandleNotification(ctx context.Context, n *pgconn.Notification, _ *pgx.Conn) error {
	switch n.Channel {
	case EventsChannel:
		h.OnEvent(ctx, n.Payload)
	case SessionsChannel:
		h.OnSession(ctx, n.Payload)
	}
	return nil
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

// OnEvent handles a nosey_events NOTIFY. The payload is the row id.
func (h *Hub) OnEvent(ctx context.Context, id string) {
	e, err := h.store.Event(ctx, id)
	if err != nil {
		h.readFailed(id, "event", err)
		return
	}
	h.publish(eventMessage(e), func(s *Subscription) bool { return s.filter.Matches(e) })
}

// OnSession handles a nosey_sessions NOTIFY. The payload is the session id.
// Session messages go to every stream, whatever its filters.
func (h *Hub) OnSession(ctx context.Context, id string) {
	sess, err := h.store.Session(ctx, id)
	if err != nil {
		h.readFailed(id, "session", err)
		return
	}
	h.publish(Message{Data: sess}, func(*Subscription) bool { return true })
}

// DropAll closes every open stream.
func (h *Hub) DropAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		delete(h.subs, s)
		s.drop()
	}
}

func eventMessage(e Event) Message {
	return Message{ID: SeqCursor(e.Seq), Data: e}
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
