package dashboard

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mdijkstra-oss/nosey/backend/internal/event"
	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

const maxFacetValues = 50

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
	return w
}

func (f EventFilter) sensitiveValues() []bool {
	out := make([]bool, len(f.Sensitive))
	for i, s := range f.Sensitive {
		out[i] = s == "true"
	}
	return out
}

func (q SessionQuery) where() sq.And {
	w := sq.And{}
	if q.Cursor > 0 {
		w = append(w, sq.Lt{"seq": q.Cursor})
	}
	if len(q.SessionIDs) > 0 {
		w = append(w, sq.Eq{"session_id": q.SessionIDs})
	}
	if len(q.Status) > 0 {
		status := sq.Or{}
		for _, s := range q.Status {
			switch Status(s) {
			case StatusLive:
				status = append(status, sq.Expr(liveSQL, event.MaxSessionAge))
			case StatusStale:
				status = append(status, sq.Expr(staleSQL, event.MaxSessionAge))
			case StatusEnded:
				status = append(status, sq.Expr("ended_at IS NOT NULL"))
			}
		}
		w = append(w, status)
	}
	return w
}

// Store reads the log. It only ever SELECTs.
type Store interface {
	Sessions(ctx context.Context, q SessionQuery) (SessionsPage, error)
	Events(ctx context.Context, q EventQuery) (EventsPage, error)
	Facets(ctx context.Context, f EventFilter) (Facets, error)
	// EventHead returns the newest seq of all events, whatever the filters.
	EventHead(ctx context.Context) (int64, error)
	// EventsAfter returns the rows with seq greater than after, in seq order.
	EventsAfter(ctx context.Context, f EventFilter, after int64, limit int) ([]event.AuditEvent, error)
	// SessionChangesAfter returns the sessions with change_seq greater than after, in change_seq order.
	SessionChangesAfter(ctx context.Context, after int64, limit int) ([]Session, error)
	// LatestSessionChanges returns the limit sessions that changed last.
	LatestSessionChanges(ctx context.Context, limit int) ([]Session, error)
}

// pgStore is the Store on the app role pool.
type pgStore struct{ pool *pgxpool.Pool }

// Pagination is keyset only (BACKEND.md, Query rules): each page starts at an
// index position, so it costs the same at any depth.

// liveSQL and staleSQL hold for a session with that status. Their argument is event.MaxSessionAge.
const (
	liveSQL  = "ended_at IS NULL AND started_at >= now() - ?::interval"
	staleSQL = "ended_at IS NULL AND started_at < now() - ?::interval"
)

// selectSessions reads the status with the database clock, so the store needs none.
func selectSessions() sq.SelectBuilder {
	return psql.Select("session_id, space_id, started_at, ended_at, seq, change_seq").
		Column("CASE WHEN ended_at IS NOT NULL THEN 'ended' WHEN "+liveSQL+" THEN 'live' ELSE 'stale' END", event.MaxSessionAge).
		From("sessions")
}

func (s *pgStore) Sessions(ctx context.Context, q SessionQuery) (SessionsPage, error) {
	items, err := s.querySessions(ctx, selectSessions().Where(q.where()).
		OrderBy("seq DESC").Limit(uint64(q.Limit+1)))
	if err != nil {
		return SessionsPage{}, err
	}
	page := SessionsPage{}
	page.Items, page.NextCursor = trimPage(items, q.Limit, func(s Session) int64 { return s.Seq })
	return page, nil
}

func (s *pgStore) SessionChangesAfter(ctx context.Context, after int64, limit int) ([]Session, error) {
	return s.querySessions(ctx, selectSessions().
		Where(sq.Gt{"change_seq": after}).OrderBy("change_seq ASC").Limit(uint64(limit)))
}

func (s *pgStore) LatestSessionChanges(ctx context.Context, limit int) ([]Session, error) {
	return s.querySessions(ctx, selectSessions().
		OrderBy("change_seq DESC").Limit(uint64(limit)))
}

func scanSession(row pgx.CollectableRow) (Session, error) {
	var (
		s       Session
		started time.Time
		ended   *time.Time
	)
	if err := row.Scan(&s.SessionID, &s.SpaceID, &started, &ended, &s.Seq, &s.ChangeSeq, &s.Status); err != nil {
		return Session{}, err
	}
	s.StartedAt = wiretime.New(started)
	if ended != nil {
		t := wiretime.New(*ended)
		s.EndedAt = &t
	}
	return s, nil
}

const eventColumns = `id::text, session_id, kind, occurred_at, received_at, (payload->>'at')::timestamptz, payload->>'url',
host, path, path_pattern, is_sensitive, payload->'form', seq`

// Events reads the head before the page: a row that commits in between then
// has a seq above the head, so the stream sends it. The client drops the copy.
func (s *pgStore) Events(ctx context.Context, q EventQuery) (EventsPage, error) {
	head, err := s.EventHead(ctx)
	if err != nil {
		return EventsPage{}, err
	}
	order, next := "seq DESC", sq.Sqlizer(sq.Lt{"seq": q.Cursor})
	if q.Order == OrderAsc {
		order, next = "seq ASC", sq.Gt{"seq": q.Cursor}
	}
	sel := psql.Select(eventColumns).From("audit_events").Where(q.where(FacetNone)).
		OrderBy(order).Limit(uint64(q.Limit + 1))
	if q.Cursor > 0 {
		sel = sel.Where(next)
	}
	items, err := s.queryEvents(ctx, sel)
	if err != nil {
		return EventsPage{}, err
	}
	page := EventsPage{HeadCursor: head}
	page.Items, page.NextCursor = trimPage(items, q.Limit, func(e event.AuditEvent) int64 { return e.Seq })
	return page, nil
}

func (s *pgStore) EventHead(ctx context.Context) (int64, error) {
	var head int64
	err := s.pool.QueryRow(ctx, "SELECT coalesce(max(seq), 0) FROM audit_events").Scan(&head)
	return head, err
}

// trimPage cuts a page read with limit+1 rows to limit, and returns the seq
// of its last row when a next page exists.
func trimPage[T any](items []T, limit int, seqOf func(T) int64) ([]T, *int64) {
	if len(items) <= limit {
		return items, nil
	}
	items = items[:limit]
	next := seqOf(items[limit-1])
	return items, &next
}

func (s *pgStore) EventsAfter(ctx context.Context, f EventFilter, after int64, limit int) ([]event.AuditEvent, error) {
	return s.queryEvents(ctx, psql.Select(eventColumns).From("audit_events").
		Where(f.where(FacetNone)).Where(sq.Gt{"seq": after}).
		OrderBy("seq ASC").Limit(uint64(limit)))
}

func scanEvent(row pgx.CollectableRow) (event.AuditEvent, error) {
	var (
		e                  event.AuditEvent
		kind               string
		occurred, received time.Time
		at                 time.Time
		form               []byte
	)
	if err := row.Scan(&e.ID, &e.SessionID, &kind, &occurred, &received, &at, &e.URL,
		&e.Host, &e.Path, &e.PathPattern, &e.IsSensitive, &form, &e.Seq); err != nil {
		return event.AuditEvent{}, err
	}
	e.OccurredAt = wiretime.New(occurred)
	e.ReceivedAt = wiretime.New(received)
	e.At = wiretime.New(at)
	switch event.Kind(kind) {
	case event.KindNavigation:
		e.Detail = event.Navigation{}
	case event.KindFormSubmitted:
		var d event.FormSubmitted
		if err := json.Unmarshal(form, &d.Form); err != nil {
			return event.AuditEvent{}, fmt.Errorf("form of event %s: %w", e.ID, err)
		}
		e.Detail = d
	default:
		return event.AuditEvent{}, fmt.Errorf("event %s has kind %q", e.ID, kind)
	}
	return e, nil
}

// facetQueries lists each facet with the code that reads its result, so the
// queue order and the read order cannot drift apart.
var facetQueries = []struct {
	facet   Facet
	collect func(pgx.BatchResults, *Facets) error
}{
	{FacetKind, func(r pgx.BatchResults, out *Facets) (err error) { out.Kind, err = collectFacet[string](r); return err }},
	{FacetHost, func(r pgx.BatchResults, out *Facets) (err error) { out.Host, err = collectFacet[string](r); return err }},
	{FacetPathPattern, func(r pgx.BatchResults, out *Facets) (err error) {
		out.PathPattern, err = collectFacet[string](r)
		return err
	}},
	{FacetSensitive, func(r pgx.BatchResults, out *Facets) (err error) {
		out.IsSensitive, err = collectFacet[bool](r)
		return err
	}},
	{FacetSession, func(r pgx.BatchResults, out *Facets) (err error) {
		out.SessionID, err = collectFacet[string](r)
		return err
	}},
}

// Facets runs one GROUP BY per facet in one round trip. Each facet leaves out
// its own filter, so a checked value does not hide the other values of its group.
func (s *pgStore) Facets(ctx context.Context, f EventFilter) (Facets, error) {
	batch := &pgx.Batch{}
	for _, fq := range facetQueries {
		col := string(fq.facet)
		sql, args, err := psql.Select(col, "count(*)").From("audit_events").Where(f.where(fq.facet)).
			GroupBy(col).OrderBy("count(*) DESC", col).Limit(maxFacetValues).ToSql()
		if err != nil {
			return Facets{}, err
		}
		batch.Queue(sql, args...)
	}
	results := s.pool.SendBatch(ctx, batch)
	defer results.Close()

	var out Facets
	for _, fq := range facetQueries {
		if err := fq.collect(results, &out); err != nil {
			return Facets{}, err
		}
	}
	return out, nil
}

func collectFacet[T string | bool](results pgx.BatchResults) ([]FacetValue[T], error) {
	rows, err := results.Query()
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (FacetValue[T], error) {
		var v FacetValue[T]
		err := row.Scan(&v.Value, &v.Count)
		return v, err
	})
}

func (s *pgStore) querySessions(ctx context.Context, sel sq.SelectBuilder) ([]Session, error) {
	sql, args, err := sel.ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanSession)
}

func (s *pgStore) queryEvents(ctx context.Context, sel sq.SelectBuilder) ([]event.AuditEvent, error) {
	sql, args, err := sel.ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanEvent)
}
