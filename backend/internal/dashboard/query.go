package dashboard

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// EventFilter holds the filters of GET /v1/events, /v1/events/facets and
// /v1/events/stream. A filter takes several values as repeated keys
// (kind=a&kind=b). Values of one field are OR, different fields are AND
// (BACKEND.md, Common parameters).
type EventFilter struct {
	SessionIDs   []string  `query:"session_id,explode"`
	Kinds        []string  `query:"kind,explode" enum:"navigation,form_submitted"`
	Hosts        []string  `query:"host,explode"`
	PathPatterns []string  `query:"path_pattern,explode"`
	Sensitive    []string  `query:"is_sensitive,explode" enum:"true,false"`
	From         time.Time `query:"from" doc:"inclusive"`
	To           time.Time `query:"to" doc:"exclusive"`
}

type Order string

const (
	OrderDesc Order = "desc"
	OrderAsc  Order = "asc"
)

// EventQuery is one page request of GET /v1/events.
type EventQuery struct {
	EventFilter
	Order  Order  `query:"order" enum:"desc,asc" default:"desc"`
	Cursor string `query:"cursor" doc:"next_cursor of the previous page"`
	Limit  int    `query:"limit" default:"100" minimum:"1" maximum:"500"`
}

func (q *EventQuery) Resolve(huma.Context) []error {
	if q.Cursor == "" {
		return nil
	}
	if _, err := decodeEventCursor(q.Cursor); err != nil {
		return []error{&huma.ErrorDetail{Location: "query.cursor", Message: err.Error(), Value: q.Cursor}}
	}
	return nil
}

// SessionQuery is one page request of GET /v1/sessions.
type SessionQuery struct {
	Statuses []Status  `query:"status,explode" enum:"live,ended"`
	From     time.Time `query:"from" doc:"inclusive, on started_at"`
	To       time.Time `query:"to" doc:"exclusive, on started_at"`
	Cursor   string    `query:"cursor" doc:"next_cursor of the previous page"`
	Limit    int       `query:"limit" default:"100" minimum:"1" maximum:"500"`
}

func (q *SessionQuery) Resolve(huma.Context) []error {
	if q.Cursor == "" {
		return nil
	}
	if _, err := DecodeCursor(q.Cursor); err != nil {
		return []error{&huma.ErrorDetail{Location: "query.cursor", Message: err.Error(), Value: q.Cursor}}
	}
	return nil
}

// wants reports if the query lists status, or lists none.
func (q SessionQuery) wants(status Status) bool {
	return len(q.Statuses) == 0 || slices.Contains(q.Statuses, status)
}

// StreamQuery opens GET /v1/events/stream.
type StreamQuery struct {
	EventFilter
	After       string `query:"after" doc:"head_cursor of a GET /v1/events page"`
	LastEventID string `header:"Last-Event-ID"`
}

func (q *StreamQuery) Resolve(huma.Context) []error {
	if _, _, err := q.start(); err != nil {
		location, value := "query.after", q.After
		if q.LastEventID != "" {
			location, value = "header.Last-Event-ID", q.LastEventID
		}
		return []error{&huma.ErrorDetail{Location: location, Message: err.Error(), Value: value}}
	}
	return nil
}

// start is the stream position to resume after. Last-Event-ID wins over
// after, because EventSource sends it on every reconnect. ok is false for "now".
func (q StreamQuery) start() (seq int64, ok bool, err error) {
	cursor := q.LastEventID
	if cursor == "" {
		cursor = q.After
	}
	if cursor == "" {
		return 0, false, nil
	}
	seq, err = DecodeSeqCursor(cursor)
	return seq, err == nil, err
}

// Matches applies the filter to one event in memory, for the live stream.
func (f EventFilter) Matches(e Event) bool {
	return matchAny(f.SessionIDs, e.SessionID) &&
		matchAny(f.Kinds, string(e.Kind)) &&
		matchAny(f.Hosts, e.Host) &&
		matchAny(f.PathPatterns, e.PathPattern) &&
		matchAny(f.Sensitive, strconv.FormatBool(e.IsSensitive)) &&
		(f.From.IsZero() || !e.OccurredAt.Before(f.From)) &&
		(f.To.IsZero() || e.OccurredAt.Before(f.To))
}

func matchAny(allowed []string, v string) bool {
	return len(allowed) == 0 || slices.Contains(allowed, v)
}

// Facet names a filter that is also a facet. The column names come from this
// closed set only, never from the request.
type Facet string

const (
	FacetNone        Facet = ""
	FacetKind        Facet = "kind"
	FacetHost        Facet = "host"
	FacetPathPattern Facet = "path_pattern"
	FacetSensitive   Facet = "is_sensitive"
	FacetSession     Facet = "session_id"
)

var allFacets = []Facet{FacetKind, FacetHost, FacetPathPattern, FacetSensitive, FacetSession}

// sqlWhere collects conditions and positional arguments.
type sqlWhere struct {
	conds []string
	args  []any
}

func (w *sqlWhere) arg(v any) string {
	w.args = append(w.args, v)
	return "$" + strconv.Itoa(len(w.args))
}

func (w *sqlWhere) add(cond string) { w.conds = append(w.conds, cond) }

func (w *sqlWhere) String() string {
	if len(w.conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(w.conds, " AND ")
}

// apply adds the filter, leaving out the one facet named by skip, so a facet
// counts with every filter except its own.
func (f EventFilter) apply(w *sqlWhere, skip Facet) {
	if len(f.SessionIDs) > 0 && skip != FacetSession {
		w.add("session_id = ANY(" + w.arg(f.SessionIDs) + ")")
	}
	if len(f.Kinds) > 0 && skip != FacetKind {
		w.add("kind = ANY(" + w.arg(f.Kinds) + ")")
	}
	if len(f.Hosts) > 0 && skip != FacetHost {
		w.add("host = ANY(" + w.arg(f.Hosts) + ")")
	}
	if len(f.PathPatterns) > 0 && skip != FacetPathPattern {
		w.add("path_pattern = ANY(" + w.arg(f.PathPatterns) + ")")
	}
	if len(f.Sensitive) > 0 && skip != FacetSensitive {
		w.add("is_sensitive = ANY(" + w.arg(f.sensitiveValues()) + ")")
	}
	if !f.From.IsZero() {
		w.add("occurred_at >= " + w.arg(f.From))
	}
	if !f.To.IsZero() {
		w.add("occurred_at < " + w.arg(f.To))
	}
}

func (f EventFilter) sensitiveValues() []bool {
	out := make([]bool, len(f.Sensitive))
	for i, s := range f.Sensitive {
		out[i] = s == "true"
	}
	return out
}
