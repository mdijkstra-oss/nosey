package ingest

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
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

// Handler serves POST /v1/events.
type Handler struct {
	store      Store
	sensitive  []string
	perIP      *platform.KeyedLimiter
	perSession *platform.KeyedLimiter
	now        func() time.Time
	log        *slog.Logger
}

// Option changes a Handler default; tests use it.
type Option func(*Handler)

func WithClock(now func() time.Time) Option { return func(h *Handler) { h.now = now } }

func WithLimits(perIP, perSession *platform.KeyedLimiter) Option {
	return func(h *Handler) { h.perIP, h.perSession = perIP, perSession }
}

func NewHandler(store Store, sensitivePaths []string, log *slog.Logger, opts ...Option) *Handler {
	h := &Handler{
		store:      store,
		sensitive:  sensitivePaths,
		perIP:      platform.NewKeyedLimiter(20, 40),
		perSession: platform.NewKeyedLimiter(10, 30),
		now:        time.Now,
		log:        log,
	}
	for _, o := range opts {
		o(h)
	}
	return h
}

// ServeHTTP runs the checks in the order of the BACKEND.md sequence diagram:
// the cheap per-IP limit before any database work, the per-session limit
// only for a known session, and redaction before the insert.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.perIP.Allow(platform.ClientIP(r)) {
		platform.WriteError(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)

	// Requiring application/json makes a browser send a preflight; a "simple" text/plain POST cannot slip past CORS.
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		platform.WriteError(w, http.StatusUnsupportedMediaType, "unsupported_media_type")
		return
	}

	sessionID := r.Header.Get("X-Session-Id")
	if sessionID == "" || len(sessionID) > maxSessionIDLength {
		platform.WriteError(w, http.StatusUnauthorized, "unknown_session")
		return
	}
	started, live, err := h.store.LiveSession(r.Context(), sessionID)
	if err != nil {
		h.fail(r.Context(), w, "session lookup", err)
		return
	}
	if !live || h.now().Sub(started) > MaxSessionAge {
		platform.WriteError(w, http.StatusUnauthorized, "unknown_session")
		return
	}
	if !h.perSession.Allow(sessionID) {
		platform.WriteError(w, http.StatusTooManyRequests, "rate_limited")
		return
	}

	event, err := Decode(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			platform.WriteError(w, http.StatusRequestEntityTooLarge, "body_too_large")
			return
		}
		platform.WriteError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	if skew := h.now().Sub(event.At.Time).Abs(); skew > MaxClockSkew {
		platform.WriteError(w, http.StatusBadRequest, "clock_skew")
		return
	}

	rec, err := h.record(sessionID, event)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	if err := h.store.Insert(r.Context(), rec); err != nil {
		h.fail(r.Context(), w, "insert event", err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (h *Handler) record(sessionID string, e Event) (Record, error) {
	loc, err := Locate(e.URL, h.sensitive)
	if err != nil {
		return Record{}, err
	}
	redacted := e
	if redacted.URL, err = Redact(e.URL); err != nil {
		return Record{}, err
	}
	if e.Form != nil {
		form := *e.Form
		if form.Action != nil {
			action, err := Redact(*form.Action)
			if err != nil {
				return Record{}, err
			}
			form.Action = &action
		}
		redacted.Form = &form
	}
	return Record{SessionID: sessionID, OccurredAt: e.At.Time, Location: loc, Payload: redacted}, nil
}

func (h *Handler) fail(ctx context.Context, w http.ResponseWriter, what string, err error) {
	h.log.ErrorContext(ctx, what, slog.String("error", err.Error()))
	platform.WriteError(w, http.StatusInternalServerError, "internal")
}
