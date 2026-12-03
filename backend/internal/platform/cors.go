package platform

import (
	"log/slog"
	"net/http"
	"sync"
)

// maxLoggedOrigins bounds the memory a client can fill with made-up Origin values.
const maxLoggedOrigins = 100

// CORS sets the ingest CORS headers (BACKEND.md, CORS) and logs each new Origin
// once per instance, so the real extension origin can be put in the config.
// It sends no credentials header: ingest authenticates with X-Session-Id.
type CORS struct {
	origin string
	log    *slog.Logger

	mu   sync.Mutex
	seen map[string]struct{}
}

func NewCORS(origin string, log *slog.Logger) *CORS {
	return &CORS{origin: origin, log: log, seen: make(map[string]struct{})}
}

func (c *CORS) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.logOrigin(r)
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", c.origin)
		h.Set("Access-Control-Allow-Methods", "POST")
		h.Set("Access-Control-Allow-Headers", "Content-Type, X-Session-Id")
		h.Set("Access-Control-Max-Age", "600")
		if c.origin != "*" {
			h.Add("Vary", "Origin")
		}
		next.ServeHTTP(w, r)
	})
}

// Preflight answers OPTIONS with 204; Wrap adds the headers.
func Preflight(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (c *CORS) logOrigin(r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return
	}
	c.mu.Lock()
	_, known := c.seen[origin]
	full := len(c.seen) >= maxLoggedOrigins
	if !known && !full {
		c.seen[origin] = struct{}{}
	}
	c.mu.Unlock()
	if !known && !full {
		c.log.Info("ingest origin seen", slog.String("origin", origin), slog.String("allowed", c.origin))
	}
}
