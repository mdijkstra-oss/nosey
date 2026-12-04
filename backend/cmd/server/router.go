package main

import (
	"log/slog"
	"net/http"
	"path"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
)

// feature is a slice that adds its routes to the API.
type feature interface {
	Register(api huma.API)
}

// newRouter is the route table of BACKEND.md (Endpoints). Each slice adds its
// own routes.
func newRouter(log *slog.Logger, apiDocs bool, features ...feature) http.Handler {
	router := chi.NewMux()
	router.Use(accessLog(log))

	api := humachi.New(router, apiConfig(apiDocs))
	for _, f := range features {
		f.Register(api)
	}
	return router
}

// apiConfig keeps the Huma defaults (422 for validation, RFC 9457 problem
// details) and turns off the schema routes and the $schema field and Link
// header in responses. The OpenAPI and docs routes are for local use only.
func apiConfig(apiDocs bool) huma.Config {
	cfg := huma.DefaultConfig("nosey", "1.0.0")
	cfg.Components.Schemas = huma.NewMapRegistry("#/components/schemas/", schemaName)
	if !apiDocs {
		cfg.OpenAPIPath = ""
		cfg.DocsPath = ""
	}
	cfg.SchemasPath = ""
	cfg.CreateHooks = nil
	return cfg
}

// schemaName prefixes the package: ingest and dashboard both declare an Event
// type, and Huma refuses two schemas with one name.
func schemaName(t reflect.Type, hint string) string {
	name := huma.DefaultSchemaNamer(t, hint)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if pkg := t.PkgPath(); pkg != "" {
		return path.Base(pkg) + "." + name
	}
	return name
}

// accessLog logs the path only: query strings can hold session ids. It logs
// Origin so the real extension origin can be put in BACKEND_CORS_ORIGIN, and
// the per-IP rate limit key so a deploy can check it differs per client.
func accessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			log.LogAttrs(r.Context(), slog.LevelInfo, "request",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.String("origin", r.Header.Get("Origin")),
				slog.String("client_ip", r.Header.Get(ingest.ClientIPHeader)),
				slog.Int("status", ww.Status()),
				slog.Duration("duration", time.Since(start)),
			)
		})
	}
}
