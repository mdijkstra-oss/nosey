package dashboard

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgxlisten"
)

// PingInterval keeps proxies from closing an idle stream (BACKEND.md, Live updates).
const PingInterval = 15 * time.Second

// ResumeOverlap is how many seq values before the cursor a stream start reads
// again. Concurrent inserts draw seq in one order and can commit in another, so
// a row below the cursor can commit after the client saw the cursor. The client
// drops the rows it already holds by id.
const ResumeOverlap = 200

// Config sets the dashboard API. A zero Ping or BacklogPage means the default.
type Config struct {
	Ping        time.Duration
	BacklogPage int
}

// API is the dashboard slice: its routes, the hub that feeds the streams, and
// the LISTEN connection that feeds the hub.
type API struct {
	store    Store
	hub      *Hub
	listener *pgxlisten.Listener
	cfg      Config
	log      *slog.Logger
}

// New serves the dashboard on the app role pool. Call Listen to start the
// live updates.
func New(pool *pgxpool.Pool, cfg Config, log *slog.Logger) *API {
	store := &pgStore{pool: pool}
	hub := newHub(store, log)
	a := newAPI(store, hub, cfg, log)
	a.listener = newListener(pool, hub, log)
	return a
}

// Listen holds the LISTEN connection of this instance until ctx ends
// (BACKEND.md, Live updates). It blocks, so run it in its own goroutine. It
// reconnects after a lost connection and returns only when ctx ends.
func (a *API) Listen(ctx context.Context) error {
	return a.listener.Listen(ctx)
}

// CloseStreams ends every open SSE stream. The server calls it when it shuts
// down, so the streams do not hold the shutdown.
func (a *API) CloseStreams() { a.hub.DropAll() }

func newAPI(store Store, hub *Hub, cfg Config, log *slog.Logger) *API {
	if cfg.Ping == 0 {
		cfg.Ping = PingInterval
	}
	if cfg.BacklogPage == 0 {
		cfg.BacklogPage = BacklogPage
	}
	return &API{store: store, hub: hub, cfg: cfg, log: log}
}

type sessionsOutput struct{ Body SessionsPage }
type eventsOutput struct{ Body EventsPage }
type facetsOutput struct{ Body Facets }

// Register adds the dashboard routes. The gateway asks for the login before a
// request reaches them (GATEWAY.md).
func (a *API) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-sessions",
		Method:      http.MethodGet,
		Path:        "/v1/sessions",
	}, a.sessions)

	huma.Register(api, huma.Operation{
		OperationID: "list-events",
		Method:      http.MethodGet,
		Path:        "/v1/events",
	}, a.events)

	huma.Register(api, huma.Operation{
		OperationID: "count-event-facets",
		Method:      http.MethodGet,
		Path:        "/v1/events/facets",
	}, a.facets)

	sse.Register(api, huma.Operation{
		OperationID: "stream-events",
		Method:      http.MethodGet,
		Path:        "/v1/events/stream",
		Middlewares: huma.Middlewares{prepareStream},
	}, map[string]any{
		"audit_event": Event{},
		"session":     Session{},
	}, a.stream)
}

// prepareStream clears the server read deadline for this connection only: a
// read deadline left in place cancels the request context once it passes.
// Huma's SSE sender sets a write deadline per message.
func prepareStream(ctx huma.Context, next func(huma.Context)) {
	_ = ctx.SetReadDeadline(time.Time{})
	ctx.SetHeader("Cache-Control", "no-cache")
	ctx.SetHeader("X-Accel-Buffering", "no")
	next(ctx)
}

func (a *API) sessions(ctx context.Context, q *SessionQuery) (*sessionsOutput, error) {
	page, err := a.store.Sessions(ctx, *q)
	if err != nil {
		return nil, a.fail(ctx, "list sessions", err)
	}
	return &sessionsOutput{Body: page}, nil
}

func (a *API) events(ctx context.Context, q *EventQuery) (*eventsOutput, error) {
	page, err := a.store.Events(ctx, *q)
	if err != nil {
		return nil, a.fail(ctx, "list events", err)
	}
	return &eventsOutput{Body: page}, nil
}

func (a *API) facets(ctx context.Context, f *EventFilter) (*facetsOutput, error) {
	facets, err := a.store.Facets(ctx, *f)
	if err != nil {
		return nil, a.fail(ctx, "facets", err)
	}
	return &facetsOutput{Body: facets}, nil
}

// stream subscribes before it reads the backlog, so a row that commits in
// between is not lost. The seen set drops the copy that then arrives twice.
func (a *API) stream(ctx context.Context, q *StreamQuery, send sse.Sender) {
	sub := a.hub.Subscribe(q.EventFilter)
	defer a.hub.Unsubscribe(sub)

	seen := map[string]bool{}
	if from := q.start(); !from.IsZero() {
		if !a.sendBacklog(ctx, send, q.EventFilter, max(from.Seq-ResumeOverlap, 0), seen) {
			return
		}
	}

	ping := time.NewTicker(a.cfg.Ping)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Dropped():
			return
		case <-ping.C:
			if send.Comment("ping") != nil {
				return
			}
		case msg := <-sub.Messages():
			if e, ok := msg.Data.(Event); ok && seen[e.ID] {
				continue
			}
			if send(sse.Message{IDString: msg.ID, Data: msg.Data}) != nil {
				return
			}
		}
	}
}

// sendBacklog sends the rows after the given seq page by page until a page
// comes back short. Live messages wait in the subscription buffer meanwhile.
func (a *API) sendBacklog(ctx context.Context, send sse.Sender, f EventFilter, after int64, seen map[string]bool) bool {
	for {
		rows, err := a.store.EventsAfter(ctx, f, after, a.cfg.BacklogPage)
		if err != nil {
			a.log.ErrorContext(ctx, "stream backlog", slog.String("error", err.Error()))
			return false
		}
		for _, e := range rows {
			msg := eventMessage(e)
			if send(sse.Message{IDString: msg.ID, Data: msg.Data}) != nil {
				return false
			}
			seen[e.ID] = true
			after = e.Seq
		}
		if len(rows) < a.cfg.BacklogPage {
			return true
		}
	}
}

func (a *API) fail(ctx context.Context, what string, err error) error {
	a.log.ErrorContext(ctx, what, slog.String("error", err.Error()))
	return huma.Error500InternalServerError("internal error")
}
