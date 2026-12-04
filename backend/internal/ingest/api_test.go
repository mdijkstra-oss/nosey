package ingest_test

import (
	"log/slog"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/go-chi/chi/v5"
)

var quietLog = slog.New(slog.DiscardHandler)

// newTestAPI is a Huma API on chi, the router the server uses.
func newTestAPI(t *testing.T) humatest.TestAPI {
	t.Helper()
	return humatest.Wrap(t, humachi.New(chi.NewMux(), huma.DefaultConfig("test", "1.0.0")))
}
