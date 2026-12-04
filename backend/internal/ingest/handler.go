package ingest

import (
	"context"
	"errors"
	"log/slog"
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

// MaxBodyBytes is the body limit from BACKEND.md (Limits).
const MaxBodyBytes = 16 << 10

// ClientIPHeader carries the client address that the gateway writes over any
// incoming value. Scaleway documents no use of this name, so nothing between
// the gateway and the backend sets it (GATEWAY.md, Client address).
const ClientIPHeader = "X-Nosey-Client-IP"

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
		perIP:      tollbooth.NewLimiter(cfg.PerIP.PerSecond, nil).SetBurst(cfg.PerIP.Burst),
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
		// Requests without the header share one key, so the limit still holds.
		if tollbooth.LimitByKeys(h.perIP, []string{ctx.Header(ClientIPHeader)}) != nil {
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

// requireLiveSession runs the session check and the per-session limit before
// Huma reads the body. checkSession logs a store error.
func (h *Handler) requireLiveSession(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		sessionID := ctx.Header("X-Session-Id")
		err := h.checkSession(ctx.Context(), sessionID)
		if errors.Is(err, errUnknownSession) {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "unknown session")
			return
		}
		if err != nil {
			_ = huma.WriteErr(api, ctx, http.StatusInternalServerError, "internal error")
			return
		}
		if tollbooth.LimitByKeys(h.perSession, []string{sessionID}) != nil {
			_ = huma.WriteErr(api, ctx, http.StatusTooManyRequests, "too many requests for this session")
			return
		}
		next(ctx)
	}
}

// post maps the errors of save. save logs a store error.
func (h *Handler) post(ctx context.Context, in *postInput) (*struct{}, error) {
	err := h.save(ctx, in.SessionID, in.Body)
	var field *invalidField
	if errors.As(err, &field) {
		return nil, huma.Error422UnprocessableEntity("validation failed",
			&huma.ErrorDetail{Location: "body." + field.field, Message: field.message})
	}
	if err != nil {
		return nil, huma.Error500InternalServerError("internal error")
	}
	return nil, nil
}
