package dashboard

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/danielgtaylor/huma/v2/sse"
)

// PingInterval keeps proxies from closing an idle stream (BACKEND.md, Live updates).
const PingInterval = 15 * time.Second

// ResumeOverlap is how many seq values before the cursor a stream start reads
// again. Concurrent inserts draw seq in one order and can commit in another, so
// a row below the cursor can commit after the client saw the cursor. The client
// drops the rows it already holds by id.
const ResumeOverlap = 200

// Login is the dashboard credential pair (BACKEND.md, Dashboard authentication).
type Login struct {
	User     string
	Password string
}

// API serves the dashboard routes.
type API struct {
	store Store
	hub   *Hub
	login Login
	log   *slog.Logger
	ping  time.Duration
	page  int
}

func NewAPI(store Store, hub *Hub, login Login, log *slog.Logger) *API {
	return &API{store: store, hub: hub, login: login, log: log, ping: PingInterval, page: BacklogPage}
}

// WithPing returns a copy with another ping interval. Tests use it.
func (a *API) WithPing(d time.Duration) *API {
	c := *a
	c.ping = d
	return &c
}

// WithBacklogPage returns a copy with another backlog page size. Tests use it.
func (a *API) WithBacklogPage(n int) *API {
	c := *a
	c.page = n
	return &c
}

type sessionsOutput struct{ Body SessionsPage }
type eventsOutput struct{ Body EventsPage }
type facetsOutput struct{ Body Facets }

// Register adds the dashboard routes, each behind basic auth.
func (a *API) Register(api huma.API) {
	login := requireLogin(api, a.login)

	huma.Register(api, huma.Operation{
		OperationID:   "check-login",
		Method:        http.MethodGet,
		Path:          "/v1/auth",
		DefaultStatus: http.StatusNoContent,
		Middlewares:   huma.Middlewares{login},
	}, func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })

	huma.Register(api, huma.Operation{
		OperationID: "list-sessions",
		Method:      http.MethodGet,
		Path:        "/v1/sessions",
		Middlewares: huma.Middlewares{login},
	}, a.sessions)

	huma.Register(api, huma.Operation{
		OperationID: "list-events",
		Method:      http.MethodGet,
		Path:        "/v1/events",
		Middlewares: huma.Middlewares{login},
	}, a.events)

	huma.Register(api, huma.Operation{
		OperationID: "count-event-facets",
		Method:      http.MethodGet,
		Path:        "/v1/events/facets",
		Middlewares: huma.Middlewares{login},
	}, a.facets)

	sse.Register(api, huma.Operation{
		OperationID: "stream-events",
		Method:      http.MethodGet,
		Path:        "/v1/events/stream",
		Middlewares: huma.Middlewares{login, prepareStream},
	}, map[string]any{
		"audit_event": Event{},
		"session":     Session{},
	}, a.stream)
}

// requireLogin hashes both values before the compare, so the compare time
// does not depend on the length of either.
func requireLogin(api huma.API, login Login) func(huma.Context, func(huma.Context)) {
	wantUser := sha256.Sum256([]byte(login.User))
	wantPass := sha256.Sum256([]byte(login.Password))
	return func(ctx huma.Context, next func(huma.Context)) {
		r, _ := humachi.Unwrap(ctx)
		user, pass, ok := r.BasicAuth()
		gotUser := sha256.Sum256([]byte(user))
		gotPass := sha256.Sum256([]byte(pass))
		userOK := subtle.ConstantTimeCompare(gotUser[:], wantUser[:])
		passOK := subtle.ConstantTimeCompare(gotPass[:], wantPass[:])
		if !ok || userOK&passOK != 1 {
			ctx.SetHeader("WWW-Authenticate", `Basic realm="nosey", charset="UTF-8"`)
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(ctx)
	}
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
	if page.Items == nil {
		page.Items = []Session{}
	}
	return &sessionsOutput{Body: page}, nil
}

func (a *API) events(ctx context.Context, q *EventQuery) (*eventsOutput, error) {
	page, err := a.store.Events(ctx, *q)
	if err != nil {
		return nil, a.fail(ctx, "list events", err)
	}
	if page.Items == nil {
		page.Items = []Event{}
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
	if from, ok, _ := q.start(); ok {
		if !a.sendBacklog(ctx, send, q.EventFilter, max(from-ResumeOverlap, 0), seen) {
			return
		}
	}

	ping := time.NewTicker(a.ping)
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
		rows, err := a.store.EventsAfter(ctx, f, after, a.page)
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
		if len(rows) < a.page {
			return true
		}
	}
}

func (a *API) fail(ctx context.Context, what string, err error) error {
	a.log.ErrorContext(ctx, what, slog.String("error", err.Error()))
	return huma.Error500InternalServerError("internal error")
}
