package ingest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/didip/tollbooth/v8"
	"github.com/didip/tollbooth/v8/limiter"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/cors"
)

// Limits from BACKEND.md (Session authentication, Limits).
const (
	MaxBodyBytes       = 16 << 10
	MaxClockSkew       = 5 * time.Minute
	maxSessionIDLength = 256
	// MaxSessionAge bounds how long a session id that never got an ended
	// webhook can write events. A lost ended webhook otherwise leaves it open for good.
	MaxSessionAge = 24 * time.Hour
)

// Rate is a token bucket per key, in memory and per instance.
type Rate struct {
	PerSecond float64
	Burst     int
}

var (
	PerIPRate      = Rate{PerSecond: 20, Burst: 40}
	PerSessionRate = Rate{PerSecond: 10, Burst: 30}
)

// Config sets the ingest handler. A zero PerIP, PerSession or Now means the default.
type Config struct {
	SensitivePaths []string
	CORSOrigin     string
	PerIP          Rate
	PerSession     Rate
	Now            func() time.Time
}

// Handler serves POST /v1/events.
type Handler struct {
	store      Store
	sensitive  []string
	cors       *cors.Cors
	perIP      *limiter.Limiter
	perSession *limiter.Limiter
	now        func() time.Time
	log        *slog.Logger
}

// New serves ingest on the app role pool.
func New(pool *pgxpool.Pool, cfg Config, log *slog.Logger) (*Handler, error) {
	return newHandler(&pgStore{pool: pool}, cfg, log)
}

func newHandler(store Store, cfg Config, log *slog.Logger) (*Handler, error) {
	sensitive := SensitivePrefixes(cfg.SensitivePaths)
	if len(sensitive) == 0 {
		return nil, errors.New("BACKEND_SENSITIVE_PATHS holds no path")
	}
	if cfg.PerIP == (Rate{}) {
		cfg.PerIP = PerIPRate
	}
	if cfg.PerSession == (Rate{}) {
		cfg.PerSession = PerSessionRate
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Handler{
		store:     store,
		sensitive: sensitive,
		// No credentials: ingest authenticates with X-Session-Id, not cookies.
		cors: cors.New(cors.Options{
			AllowedOrigins: []string{cfg.CORSOrigin},
			AllowedMethods: []string{http.MethodPost},
			AllowedHeaders: []string{"Content-Type", "X-Session-Id"},
			MaxAge:         600,
		}),
		// The gateway replaces X-Forwarded-For with the one client address it
		// trusts. Scaleway does not document if the private endpoint appends to
		// it, so the limit keys on the first entry: tollbooth clamps an index
		// past the left end to it (BACKEND.md, Limits).
		perIP: tollbooth.NewLimiter(cfg.PerIP.PerSecond, nil).SetBurst(cfg.PerIP.Burst).
			SetIPLookup(limiter.IPLookup{Name: "X-Forwarded-For", IndexFromRight: math.MaxInt}),
		perSession: tollbooth.NewLimiter(cfg.PerSession.PerSecond, nil).SetBurst(cfg.PerSession.Burst),
		now:        cfg.Now,
		log:        log,
	}, nil
}

type postInput struct {
	SessionID string `header:"X-Session-Id"`
	Body      Event
}

// Register adds POST and OPTIONS /v1/events. The middlewares run in the check
// order of BACKEND.md (Session authentication): the cheap checks first, the
// session lookup last, all before Huma reads and validates the body.
func (h *Handler) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "post-event",
		Method:        http.MethodPost,
		Path:          "/v1/events",
		DefaultStatus: http.StatusCreated,
		MaxBodyBytes:  MaxBodyBytes,
		Middlewares: huma.Middlewares{
			h.applyCORS,
			h.limitPerIP(api),
			requireJSON(api),
			h.requireLiveSession(api),
		},
	}, h.post)

	huma.Register(api, huma.Operation{
		OperationID:   "preflight-event",
		Method:        http.MethodOptions,
		Path:          "/v1/events",
		DefaultStatus: http.StatusNoContent,
		Middlewares:   huma.Middlewares{h.applyCORS},
	}, func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
}

// applyCORS answers a real preflight with 204 itself and adds the CORS
// headers to every other request.
func (h *Handler) applyCORS(ctx huma.Context, next func(huma.Context)) {
	r, w := humachi.Unwrap(ctx)
	h.cors.ServeHTTP(w, r, func(http.ResponseWriter, *http.Request) { next(ctx) })
}

func (h *Handler) limitPerIP(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		// LimitByRequest would echo X-Forwarded-For and the remote address in
		// response headers, and skips requests without X-Forwarded-For. These
		// share one key here instead, so the limit still holds.
		r, _ := humachi.Unwrap(ctx)
		if tollbooth.LimitByKeys(h.perIP, tollbooth.BuildKeys(h.perIP, r)[0]) != nil {
			_ = huma.WriteErr(api, ctx, http.StatusTooManyRequests, "too many requests from this address")
			return
		}
		next(ctx)
	}
}

// requireJSON makes a browser send a preflight: a "simple" text/plain POST
// cannot skip CORS.
func requireJSON(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if mt, _, err := mime.ParseMediaType(ctx.Header("Content-Type")); err != nil || mt != "application/json" {
			_ = huma.WriteErr(api, ctx, http.StatusUnsupportedMediaType, "content type must be application/json")
			return
		}
		next(ctx)
	}
}

// requireLiveSession accepts a session from a signed started webhook that has
// not ended and is younger than MaxSessionAge, then applies the per-session limit.
func (h *Handler) requireLiveSession(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		sessionID := ctx.Header("X-Session-Id")
		if sessionID == "" || len(sessionID) > maxSessionIDLength {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "unknown session")
			return
		}
		started, live, err := h.store.LiveSession(ctx.Context(), sessionID)
		if err != nil {
			h.log.ErrorContext(ctx.Context(), "session lookup", slog.String("error", err.Error()))
			_ = huma.WriteErr(api, ctx, http.StatusInternalServerError, "internal error")
			return
		}
		if !live || h.now().Sub(started) > MaxSessionAge {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "unknown session")
			return
		}
		if tollbooth.LimitByKeys(h.perSession, []string{sessionID}) != nil {
			_ = huma.WriteErr(api, ctx, http.StatusTooManyRequests, "too many requests for this session")
			return
		}
		next(ctx)
	}
}

var skewMessage = fmt.Sprintf("more than %.0f minutes from server time", MaxClockSkew.Minutes())

// post redacts before the insert: the audit log is append-only.
func (h *Handler) post(ctx context.Context, in *postInput) (*struct{}, error) {
	e := in.Body
	if h.now().Sub(e.At.Time).Abs() > MaxClockSkew {
		return nil, invalid("body.at", skewMessage)
	}
	loc, err := Locate(e.URL, h.sensitive)
	if err != nil {
		return nil, invalid("body.url", err.Error())
	}
	if e.URL, err = Redact(e.URL); err != nil {
		return nil, invalid("body.url", err.Error())
	}
	if e.Form, err = redactForm(e.Form); err != nil {
		return nil, invalid("body.form.action", err.Error())
	}
	rec := Record{SessionID: in.SessionID, OccurredAt: e.At.Time, Location: loc, Payload: e}
	if err := h.store.Insert(ctx, rec); err != nil {
		h.log.ErrorContext(ctx, "insert event", slog.String("error", err.Error()))
		return nil, huma.Error500InternalServerError("internal error")
	}
	return nil, nil
}

// redactForm returns a copy, so the caller's form keeps the raw action.
func redactForm(f *Form) (*Form, error) {
	if f == nil || f.Action == nil {
		return f, nil
	}
	action, err := Redact(*f.Action)
	if err != nil {
		return nil, err
	}
	c := *f
	c.Action = &action
	return &c, nil
}

// invalid leaves out the value: a URL that fails can still hold a secret.
func invalid(location, message string) error {
	return huma.Error422UnprocessableEntity("validation failed", &huma.ErrorDetail{Location: location, Message: message})
}
