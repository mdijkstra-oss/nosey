package platform

import (
	"log/slog"
	"net/http"
	"sync"

	"github.com/rs/cors"
)

// maxLoggedOrigins bounds the memory a client can fill with made-up Origin values.
const maxLoggedOrigins = 100

// CORS applies the ingest CORS policy (BACKEND.md, CORS) and logs each new Origin
// once per instance, so the real extension origin can be put in the config.
// It allows no credentials: ingest authenticates with X-Session-Id.
type CORS struct {
	origin string
	policy *cors.Cors
	log    *slog.Logger

	mu   sync.Mutex
	seen map[string]struct{}
}

// NewCORS takes one allowed origin, or "*".
func NewCORS(origin string, log *slog.Logger) *CORS {
	return &CORS{
		origin: origin,
		policy: cors.New(cors.Options{
			AllowedOrigins: []string{origin},
			AllowedMethods: []string{http.MethodPost},
			AllowedHeaders: []string{"Content-Type", "X-Session-Id"},
			MaxAge:         600,
		}),
		log:  log,
		seen: make(map[string]struct{}),
	}
}

// Wrap answers a preflight with 204 itself and passes every other request to next.
func (c *CORS) Wrap(next http.Handler) http.Handler {
	h := c.policy.Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.logOrigin(r)
		h.ServeHTTP(w, r)
	})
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
