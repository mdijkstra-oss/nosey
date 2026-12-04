package dashboard

import (
	"slices"
	"strconv"
	"time"

	sq "github.com/Masterminds/squirrel"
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
	Order  Order `query:"order" enum:"desc,asc" default:"desc"`
	Cursor int64 `query:"cursor" minimum:"1" doc:"next_cursor of the previous page"`
	Limit  int   `query:"limit" default:"100" minimum:"1" maximum:"500"`
}

// SessionQuery is one page request of GET /v1/sessions.
type SessionQuery struct {
	Statuses []Status  `query:"status,explode" enum:"live,ended"`
	From     time.Time `query:"from" doc:"inclusive, on started_at"`
	To       time.Time `query:"to" doc:"exclusive, on started_at"`
	Cursor   int64     `query:"cursor" minimum:"1" doc:"next_cursor of the previous page"`
	Limit    int       `query:"limit" default:"100" minimum:"1" maximum:"500"`
}

// wants reports if the query lists status, or lists none.
func (q SessionQuery) wants(status Status) bool {
	return len(q.Statuses) == 0 || slices.Contains(q.Statuses, status)
}

func (q SessionQuery) where() sq.And {
	w := sq.And{}
	switch live, ended := q.wants(StatusLive), q.wants(StatusEnded); {
	case live && !ended:
		w = append(w, sq.Eq{"ended_at": nil})
	case ended && !live:
		w = append(w, sq.NotEq{"ended_at": nil})
	}
	if !q.From.IsZero() {
		w = append(w, sq.GtOrEq{"started_at": q.From})
	}
	if !q.To.IsZero() {
		w = append(w, sq.Lt{"started_at": q.To})
	}
	if q.Cursor > 0 {
		w = append(w, sq.Lt{"seq": q.Cursor})
	}
	return w
}

// StreamQuery opens GET /v1/events/stream.
type StreamQuery struct {
	EventFilter
	After       int64 `query:"after" required:"true" minimum:"0" doc:"head_cursor of a GET /v1/events page"`
	LastEventID int64 `header:"Last-Event-ID" minimum:"1"`
}

// start is the seq to continue after. Last-Event-ID wins over after, because
// EventSource sends it on every reconnect.
func (q StreamQuery) start() int64 {
	if q.LastEventID > 0 {
		return q.LastEventID
	}
	return q.After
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

// psql builds Postgres statements with $n placeholders.
var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// where is the filter as SQL, leaving out the one facet named by skip, so a
// facet counts with every filter except its own.
func (f EventFilter) where(skip Facet) sq.And {
	w := sq.And{}
	add := func(facet Facet, col string, values any, n int) {
		if n > 0 && skip != facet {
			w = append(w, sq.Eq{col: values})
		}
	}
	add(FacetSession, "session_id", f.SessionIDs, len(f.SessionIDs))
	add(FacetKind, "kind", f.Kinds, len(f.Kinds))
	add(FacetHost, "host", f.Hosts, len(f.Hosts))
	add(FacetPathPattern, "path_pattern", f.PathPatterns, len(f.PathPatterns))
	add(FacetSensitive, "is_sensitive", f.sensitiveValues(), len(f.Sensitive))
	if !f.From.IsZero() {
		w = append(w, sq.GtOrEq{"occurred_at": f.From})
	}
	if !f.To.IsZero() {
		w = append(w, sq.Lt{"occurred_at": f.To})
	}
	return w
}

func (f EventFilter) sensitiveValues() []bool {
	out := make([]bool, len(f.Sensitive))
	for i, s := range f.Sensitive {
		out[i] = s == "true"
	}
	return out
}
