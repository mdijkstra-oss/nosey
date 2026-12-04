package events

import (
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mdijkstra-oss/nosey/backend/internal/event"
)

// EventSchemaName is the name of the key event in the OpenAPI document.
const EventSchemaName = "event.Event"

// Register puts the event schema in the OpenAPI document, so the extension
// takes its KeyEvent type from the Go types (ARCHITECTURE.md, Wire contract).
// Huma leaves out a schema that nothing refers to, so a webhooks item refers
// to it. It is the entry that Webfuse sends in client_log_added.
func (r *Recorder) Register(api huma.API) {
	doc := api.OpenAPI()
	reg := doc.Components.Schemas
	reg.Map()[EventSchemaName] = reg.Schema(reflect.TypeFor[event.Event](), true, "")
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
