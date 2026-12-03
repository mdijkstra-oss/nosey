package logs

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultLimit = 100
	maxLimit     = 500
)

var errQuery = errors.New("invalid query")

// EventFilter holds the filters of GET /v1/events. Values of one field are OR,
// different fields are AND (BACKEND.md, Common parameters).
type EventFilter struct {
	SessionIDs   []string
	Kinds        []string
	Hosts        []string
	PathPatterns []string
	Sensitive    []bool
	From, To     *time.Time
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

type Order string

const (
	OrderDesc Order = "desc"
	OrderAsc  Order = "asc"
)

// EventQuery is one page request of GET /v1/events.
type EventQuery struct {
	Filter EventFilter
	Order  Order
	Cursor *Cursor
	Limit  int
}

// SessionQuery is one page request of GET /v1/sessions.
type SessionQuery struct {
	Live, Ended bool
	From, To    *time.Time
	Cursor      *Cursor
	Limit       int
}

func ParseEventFilter(q url.Values) (EventFilter, error) {
	f := EventFilter{
		SessionIDs:   nonEmpty(q["session_id"]),
		Hosts:        nonEmpty(q["host"]),
		PathPatterns: nonEmpty(q["path_pattern"]),
	}
	for _, k := range nonEmpty(q["kind"]) {
		if Kind(k) != KindNavigation && Kind(k) != KindFormSubmitted {
			return EventFilter{}, fmt.Errorf("%w: kind", errQuery)
		}
		f.Kinds = append(f.Kinds, k)
	}
	for _, s := range nonEmpty(q["is_sensitive"]) {
		if s != "true" && s != "false" {
			return EventFilter{}, fmt.Errorf("%w: is_sensitive", errQuery)
		}
		f.Sensitive = append(f.Sensitive, s == "true")
	}
	var err error
	if f.From, err = parseTime(q.Get("from")); err != nil {
		return EventFilter{}, err
	}
	if f.To, err = parseTime(q.Get("to")); err != nil {
		return EventFilter{}, err
	}
	return f, nil
}

func ParseEventQuery(q url.Values) (EventQuery, error) {
	f, err := ParseEventFilter(q)
	if err != nil {
		return EventQuery{}, err
	}
	eq := EventQuery{Filter: f, Order: OrderDesc}
	switch q.Get("order") {
	case "", "desc":
	case "asc":
		eq.Order = OrderAsc
	default:
		return EventQuery{}, fmt.Errorf("%w: order", errQuery)
	}
	if c := q.Get("cursor"); c != "" {
		cur, err := decodeEventCursor(c)
		if err != nil {
			return EventQuery{}, fmt.Errorf("%w: cursor", errQuery)
		}
		eq.Cursor = &cur
	}
	if eq.Limit, err = parseLimit(q.Get("limit")); err != nil {
		return EventQuery{}, err
	}
	return eq, nil
}

func ParseSessionQuery(q url.Values) (SessionQuery, error) {
	sq := SessionQuery{}
	statuses := nonEmpty(q["status"])
	if len(statuses) == 0 {
		sq.Live, sq.Ended = true, true
	}
	for _, s := range statuses {
		switch Status(s) {
		case StatusLive:
			sq.Live = true
		case StatusEnded:
			sq.Ended = true
		default:
			return SessionQuery{}, fmt.Errorf("%w: status", errQuery)
		}
	}
	var err error
	if sq.From, err = parseTime(q.Get("from")); err != nil {
		return SessionQuery{}, err
	}
	if sq.To, err = parseTime(q.Get("to")); err != nil {
		return SessionQuery{}, err
	}
	if c := q.Get("cursor"); c != "" {
		cur, err := DecodeCursor(c)
		if err != nil {
			return SessionQuery{}, fmt.Errorf("%w: cursor", errQuery)
		}
		sq.Cursor = &cur
	}
	if sq.Limit, err = parseLimit(q.Get("limit")); err != nil {
		return SessionQuery{}, err
	}
	return sq, nil
}

// Matches applies the filter to one event in memory, for the live stream.
func (f EventFilter) Matches(e Event) bool {
	return matchAny(f.SessionIDs, e.SessionID) &&
		matchAny(f.Kinds, string(e.Kind)) &&
		matchAny(f.Hosts, e.Host) &&
		matchAny(f.PathPatterns, e.PathPattern) &&
		matchAny(f.Sensitive, e.IsSensitive) &&
		(f.From == nil || !e.OccurredAt.Before(*f.From)) &&
		(f.To == nil || e.OccurredAt.Before(*f.To))
}

func matchAny[T comparable](allowed []T, v T) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, a := range allowed {
		if a == v {
			return true
		}
	}
	return false
}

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
		w.add("is_sensitive = ANY(" + w.arg(f.Sensitive) + ")")
	}
	if f.From != nil {
		w.add("occurred_at >= " + w.arg(*f.From))
	}
	if f.To != nil {
		w.add("occurred_at < " + w.arg(*f.To))
	}
}

func nonEmpty(values []string) []string {
	var out []string
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func parseTime(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return nil, fmt.Errorf("%w: time", errQuery)
	}
	return &t, nil
}

func parseLimit(s string) (int, error) {
	if s == "" {
		return defaultLimit, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > maxLimit {
		return 0, fmt.Errorf("%w: limit must be 1 to %d", errQuery, maxLimit)
	}
	return n, nil
}
