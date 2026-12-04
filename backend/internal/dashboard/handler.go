package dashboard

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mdijkstra-oss/nosey/backend/internal/event"
)

// Live updates (BACKEND.md): each stream polls the database. It needs no
// connection between instances and no state outside the request.
const (
	PollInterval = time.Second
	// PingInterval keeps proxies from closing an idle stream.
	PingInterval = 15 * time.Second
	// StreamPage is the number of rows per stream query.
	StreamPage = 500
)

// Config sets the dashboard handler. A zero Ping, Poll or Page means the default.
type Config struct {
	Ping time.Duration
	Poll time.Duration
	Page int
	// Shutdown closes when the server shuts down. Request contexts outlive the
	// shutdown, so an open stream would hold it for the full grace period.
	Shutdown <-chan struct{}
}

// Handler serves the dashboard routes.
type Handler struct {
	store Store
	cfg   Config
	log   *slog.Logger
}

// New serves the dashboard on the app role pool.
func New(pool *pgxpool.Pool, cfg Config, log *slog.Logger) *Handler {
	return newHandler(&pgStore{pool: pool}, cfg, log)
}

func newHandler(store Store, cfg Config, log *slog.Logger) *Handler {
	if cfg.Ping == 0 {
		cfg.Ping = PingInterval
	}
	if cfg.Poll == 0 {
		cfg.Poll = PollInterval
	}
	if cfg.Page == 0 {
		cfg.Page = StreamPage
	}
	return &Handler{store: store, cfg: cfg, log: log}
}

// EventFilter holds the filters of GET /v1/events, /v1/events/facets and
// /v1/events/stream. A filter takes several values as repeated keys
// (kind=a&kind=b). Values of one field are OR, different fields are AND
// (BACKEND.md, Common parameters).
type EventFilter struct {
	SessionIDs   []string `query:"session_id,explode"`
	Kinds        []string `query:"kind,explode" enum:"navigation,form_submitted"`
	Hosts        []string `query:"host,explode"`
	PathPatterns []string `query:"path_pattern,explode"`
	Sensitive    []string `query:"is_sensitive,explode" enum:"true,false"`
}

type Order string

const (
	OrderDesc Order = "desc"
	OrderAsc  Order = "asc"
)

// EventQuery is one page request of GET /v1/events.
type EventQuery struct {
	EventFilter
	Order  Order `query:"order" enum:"desc,asc" default:"desc"`
	Cursor int64 `query:"cursor" minimum:"1" doc:"next_cursor of the previous page"`
	Limit  int   `query:"limit" default:"100" minimum:"1" maximum:"500"`
}

// SessionQuery is one page request of GET /v1/sessions. Values of one field
// are OR, different fields are AND, as in EventFilter.
type SessionQuery struct {
	SessionIDs []string `query:"session_id,explode"`
	Status     []string `query:"status,explode" enum:"live,stale,ended"`
	Cursor     int64    `query:"cursor" minimum:"1" doc:"next_cursor of the previous page"`
	Limit      int      `query:"limit" default:"100" minimum:"1" maximum:"500"`
}

// StreamQuery opens GET /v1/events/stream.
type StreamQuery struct {
	EventFilter
	After       int64 `query:"after" required:"true" minimum:"0" doc:"head_cursor of a GET /v1/events page"`
	LastEventID int64 `header:"Last-Event-ID" minimum:"1"`
}

// start is the seq to continue after. Last-Event-ID wins over after, because
// EventSource sends it on every reconnect.
func (q StreamQuery) start() int64 {
	if q.LastEventID > 0 {
		return q.LastEventID
	}
	return q.After
}

type sessionsOutput struct{ Body SessionsPage }
type eventsOutput struct{ Body EventsPage }
type facetsOutput struct{ Body Facets }

// Register adds the dashboard routes. The gateway asks for the login before a
// request reaches them (GATEWAY.md).
func (h *Handler) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-sessions",
		Method:      http.MethodGet,
		Path:        "/v1/sessions",
	}, h.sessions)

	huma.Register(api, huma.Operation{
		OperationID: "list-events",
		Method:      http.MethodGet,
		Path:        "/v1/events",
	}, h.events)

	huma.Register(api, huma.Operation{
		OperationID: "count-event-facets",
		Method:      http.MethodGet,
		Path:        "/v1/events/facets",
	}, h.facets)

	sse.Register(api, huma.Operation{
		OperationID: "stream-events",
		Method:      http.MethodGet,
		Path:        "/v1/events/stream",
		Middlewares: huma.Middlewares{prepareStream},
	}, map[string]any{
		"audit_event": event.AuditEvent{},
		"session":     Session{},
	}, h.stream)
}

// prepareStream clears the server read deadline for this connection only: a
// read deadline left in place cancels the request context once it passes.
// Huma's SSE sender sets a write deadline per message.
func prepareStream(ctx huma.Context, next func(huma.Context)) {
	_ = ctx.SetReadDeadline(time.Time{})
	ctx.SetHeader("Cache-Control", "no-cache")
	next(ctx)
}

func (h *Handler) sessions(ctx context.Context, q *SessionQuery) (*sessionsOutput, error) {
	page, err := h.store.Sessions(ctx, *q)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	return &sessionsOutput{Body: page}, nil
}

func (h *Handler) events(ctx context.Context, q *EventQuery) (*eventsOutput, error) {
	page, err := h.store.Events(ctx, *q)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	return &eventsOutput{Body: page}, nil
}

func (h *Handler) facets(ctx context.Context, f *EventFilter) (*facetsOutput, error) {
	facets, err := h.store.Facets(ctx, *f)
	if err != nil {
		return nil, fmt.Errorf("count facets: %w", err)
	}
	return &facetsOutput{Body: facets}, nil
}

func (h *Handler) stream(ctx context.Context, q *StreamQuery, send sse.Sender) {
	events := newCursor(q.start())
	sessions, err := h.sessionCursor(ctx)
	if err == nil {
		err = h.sendChanges(ctx, send, q.EventFilter, events, sessions)
	}

	poll := time.NewTicker(h.cfg.Poll)
	defer poll.Stop()
	ping := time.NewTicker(h.cfg.Ping)
	defer ping.Stop()
	for err == nil {
		select {
		case <-ctx.Done():
			return
		case <-h.cfg.Shutdown:
			return
		case <-ping.C:
			err = send.Comment("ping")
		case <-poll.C:
			err = h.sendChanges(ctx, send, q.EventFilter, events, sessions)
		}
	}
	if ctx.Err() == nil {
		h.log.WarnContext(ctx, "stream ended", slog.String("error", err.Error()))
	}
}

// sessionCursor starts after the session changes the client loaded with GET
// /v1/sessions. They count as sent, so a change that commits late below them
// still goes out.
func (h *Handler) sessionCursor(ctx context.Context) (*cursor, error) {
	latest, err := h.store.LatestSessionChanges(ctx, ResumeOverlap)
	c := newCursor(0)
	for _, s := range latest {
		c.take(s.SessionID, s.ChangeSeq)
	}
	return c, err
}

// sendChanges sends the event rows that match the filters and every session
// change, each one once.
func (h *Handler) sendChanges(ctx context.Context, send sse.Sender, f EventFilter, events, sessions *cursor) error {
	head, err := h.store.EventHead(ctx)
	if err != nil {
		return err
	}
	err = sendNew(events, head, h.cfg.Page,
		func(after int64, limit int) ([]event.AuditEvent, error) {
			return h.store.EventsAfter(ctx, f, after, limit)
		},
		func(e event.AuditEvent) (string, int64) { return e.ID, e.Seq },
		func(e event.AuditEvent) error {
			return send(sse.Message{IDString: strconv.FormatInt(e.Seq, 10), Data: e})
		})
	if err != nil {
		return err
	}
	// A session message has no id, so Last-Event-ID stays the seq of the last event.
	// Every session change is sent, so the cursor follows the rows and needs no head.
	return sendNew(sessions, 0, h.cfg.Page,
		func(after int64, limit int) ([]Session, error) { return h.store.SessionChangesAfter(ctx, after, limit) },
		func(s Session) (string, int64) { return s.SessionID, s.ChangeSeq },
		func(s Session) error { return send(sse.Message{Data: s}) })
}
