package main

import (
	"context"
	"log/slog"
	"net/http"
	"path"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// feature is a slice that adds its routes to the API.
type feature interface {
	Register(api huma.API)
}

// newRouter is the route table of BACKEND.md (Endpoints): /healthz here, the
// other routes in their slices.
func newRouter(log *slog.Logger, features ...feature) http.Handler {
	router := chi.NewMux()
	router.Use(accessLog(log))

	api := humachi.New(router, apiConfig())
	huma.Register(api, huma.Operation{
		OperationID:   "health",
		Method:        http.MethodGet,
		Path:          "/healthz",
		DefaultStatus: http.StatusOK,
	}, func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
	for _, f := range features {
		f.Register(api)
	}
	return router
}

// apiConfig keeps the Huma defaults (422 for validation, RFC 9457 problem
// details) and turns off what this API does not serve: the OpenAPI, docs and
// schema routes, and the $schema field and Link header in responses.
func apiConfig() huma.Config {
	cfg := huma.DefaultConfig("nosey", "1.0.0")
	cfg.Components.Schemas = huma.NewMapRegistry("#/components/schemas/", schemaName)
	cfg.OpenAPIPath = ""
	cfg.DocsPath = ""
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
// Origin so the real extension origin can be put in BACKEND_CORS_ORIGIN.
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
				slog.Int("status", ww.Status()),
				slog.Duration("duration", time.Since(start)),
			)
		})
	}
}
