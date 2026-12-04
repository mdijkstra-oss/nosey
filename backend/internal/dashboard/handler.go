package dashboard

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"
	"github.com/jackc/pgx/v5/pgxpool"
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
		"audit_event": Event{},
		"session":     Session{},
	}, h.stream)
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

func (h *Handler) sessions(ctx context.Context, q *SessionQuery) (*sessionsOutput, error) {
	page, err := h.store.Sessions(ctx, *q)
	if err != nil {
		return nil, h.fail(ctx, "list sessions", err)
	}
	return &sessionsOutput{Body: page}, nil
}

func (h *Handler) events(ctx context.Context, q *EventQuery) (*eventsOutput, error) {
	page, err := h.store.Events(ctx, *q)
	if err != nil {
		return nil, h.fail(ctx, "list events", err)
	}
	return &eventsOutput{Body: page}, nil
}

func (h *Handler) facets(ctx context.Context, f *EventFilter) (*facetsOutput, error) {
	facets, err := h.store.Facets(ctx, *f)
	if err != nil {
		return nil, h.fail(ctx, "facets", err)
	}
	return &facetsOutput{Body: facets}, nil
}

func (h *Handler) fail(ctx context.Context, what string, err error) error {
	h.log.ErrorContext(ctx, what, slog.String("error", err.Error()))
	return huma.Error500InternalServerError("internal error")
}
