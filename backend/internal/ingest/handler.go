package ingest

import (
	"errors"
	"log/slog"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Config sets the event rules. A zero Now means time.Now.
type Config struct {
	SensitivePaths []string
	Now            func() time.Time
}

// Handler holds the event rules. It has no route: the webhook slice gives it
// each client log entry (BACKEND.md, Events from the audit log).
type Handler struct {
	store     Store
	sensitive []string
	now       func() time.Time
	log       *slog.Logger
}

// New stores events on the app role pool.
func New(pool *pgxpool.Pool, cfg Config, log *slog.Logger) (*Handler, error) {
	return newHandler(&pgStore{pool: pool}, cfg, log)
}

func newHandler(store Store, cfg Config, log *slog.Logger) (*Handler, error) {
	sensitive := SensitivePrefixes(cfg.SensitivePaths)
	if len(sensitive) == 0 {
		return nil, errors.New("BACKEND_SENSITIVE_PATHS holds no path")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Handler{store: store, sensitive: sensitive, now: cfg.Now, log: log}, nil
}

// Register puts the event schema in the OpenAPI document, so the extension
// takes its KeyEvent type from the Go types (ARCHITECTURE.md, Wire contract).
// Huma leaves out a schema that nothing refers to, so a webhooks item refers
// to it. It is the entry that Webfuse sends in client_log_added.
func (h *Handler) Register(api huma.API) {
	doc := api.OpenAPI()
	reg := doc.Components.Schemas
	reg.Map()[EventSchemaName] = reg.Schema(reflect.TypeFor[Event](), true, "")
	if doc.Webhooks == nil {
		doc.Webhooks = map[string]*huma.PathItem{}
	}
	doc.Webhooks["client_log_entry"] = &huma.PathItem{Post: &huma.Operation{
		OperationID: "client-log-entry",
		Summary:     "A key event in the data of a client_log_added webhook. The entry also holds session_id and space_id.",
		RequestBody: &huma.RequestBody{Required: true, Content: map[string]*huma.MediaType{
			"application/json": {Schema: &huma.Schema{Ref: "#/components/schemas/" + EventSchemaName}},
		}},
		Responses: map[string]*huma.Response{"200": {Description: "Stored, or dropped with a warning."}},
	}}
}

// EventSchemaName is the name of the key event in the OpenAPI document.
const EventSchemaName = "ingest.Event"
