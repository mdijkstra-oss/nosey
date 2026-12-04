package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

// BacklogPage is the number of rows per backlog query. A stream sends pages
// until it has caught up, then goes live (BACKEND.md, Live updates).
const BacklogPage = 500

const maxFacetValues = 50

// Store reads the log. It only ever SELECTs.
type Store interface {
	Sessions(ctx context.Context, q SessionQuery) (SessionsPage, error)
	Events(ctx context.Context, q EventQuery) (EventsPage, error)
	Facets(ctx context.Context, f EventFilter) (Facets, error)
	// EventsAfter returns the rows with seq greater than after, in seq order, for a stream start.
	EventsAfter(ctx context.Context, f EventFilter, after int64, limit int) ([]Event, error)
	Event(ctx context.Context, id string) (Event, error)
	Session(ctx context.Context, id string) (Session, error)
}

var ErrNotFound = errors.New("not found")

type PgStore struct{ pool *pgxpool.Pool }

func NewPgStore(pool *pgxpool.Pool) *PgStore { return &PgStore{pool: pool} }

// Pagination is keyset only (BACKEND.md, Query rules): each page starts at an
// index position, so it costs the same at any depth.

const sessionColumns = "session_id, space_id, started_at, ended_at"

func (s *PgStore) Sessions(ctx context.Context, q SessionQuery) (SessionsPage, error) {
	sel := psql.Select(sessionColumns).From("sessions").Where(q.where()).
		OrderBy("started_at DESC", "session_id DESC").Limit(uint64(q.Limit + 1))
	if c := q.Cursor; !c.IsZero() {
		sel = sel.Where(sq.Expr("(started_at, session_id) < (?, ?)", c.At, c.SessionID))
	}
	sql, args, err := sel.ToSql()
	if err != nil {
		return SessionsPage{}, err
	}
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return SessionsPage{}, err
	}
	items, err := pgx.CollectRows(rows, scanSession)
	if err != nil {
		return SessionsPage{}, err
	}
	page := SessionsPage{}
	page.Items, page.NextCursor = trimPage(items, q.Limit, sessionCursor)
	return page, nil
}

func (s *PgStore) Session(ctx context.Context, id string) (Session, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+sessionColumns+" FROM sessions WHERE session_id = $1", id)
	if err != nil {
		return Session{}, err
	}
	sess, err := pgx.CollectExactlyOneRow(rows, scanSession)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	return sess, err
}

func scanSession(row pgx.CollectableRow) (Session, error) {
	var (
		s       Session
		started time.Time
		ended   *time.Time
	)
	if err := row.Scan(&s.SessionID, &s.SpaceID, &started, &ended); err != nil {
		return Session{}, err
	}
	s.StartedAt = wiretime.New(started)
	s.Status = StatusLive
	if ended != nil {
		t := wiretime.New(*ended)
		s.EndedAt = &t
		s.Status = StatusEnded
	}
	return s, nil
}

const eventColumns = `id::text, session_id, kind, occurred_at, received_at, payload->>'url',
host, path, path_pattern, is_sensitive, payload->'form', seq`

// Events reads the head before the page: a row that commits in between then
// has a seq above the head, so the stream sends it. The client drops the copy.
func (s *PgStore) Events(ctx context.Context, q EventQuery) (EventsPage, error) {
	var head int64
	if err := s.pool.QueryRow(ctx, "SELECT coalesce(max(seq), 0) FROM audit_events").Scan(&head); err != nil {
		return EventsPage{}, err
	}
	cmp, dir := "<", "DESC"
	if q.Order == OrderAsc {
		cmp, dir = ">", "ASC"
	}
	sel := psql.Select(eventColumns).From("audit_events").Where(q.where(FacetNone)).
		OrderBy("occurred_at "+dir, "id "+dir).Limit(uint64(q.Limit + 1))
	if c := q.Cursor; !c.IsZero() {
		sel = sel.Where(sq.Expr("(occurred_at, id) "+cmp+" (?, ?::uuid)", c.At, c.ID))
	}
	items, err := s.queryEvents(ctx, sel)
	if err != nil {
		return EventsPage{}, err
	}
	headCursor := NewSeqCursor(head).String()
	page := EventsPage{HeadCursor: &headCursor}
	page.Items, page.NextCursor = trimPage(items, q.Limit, eventCursor)
	return page, nil
}

// trimPage cuts a page read with limit+1 rows to limit, and returns the cursor
// of its last row when a next page exists.
func trimPage[T any](items []T, limit int, cursorOf func(T) string) ([]T, *string) {
	if len(items) <= limit {
		return items, nil
	}
	items = items[:limit]
	next := cursorOf(items[limit-1])
	return items, &next
}

func (s *PgStore) EventsAfter(ctx context.Context, f EventFilter, after int64, limit int) ([]Event, error) {
	return s.queryEvents(ctx, psql.Select(eventColumns).From("audit_events").
		Where(f.where(FacetNone)).Where(sq.Gt{"seq": after}).
		OrderBy("seq ASC").Limit(uint64(limit)))
}

func (s *PgStore) Event(ctx context.Context, id string) (Event, error) {
	key, err := uuid.Parse(id)
	if err != nil {
		return Event{}, ErrNotFound
	}
	items, err := s.queryEvents(ctx, psql.Select(eventColumns).From("audit_events").Where(sq.Expr("id = ?::uuid", key.String())))
	if err != nil {
		return Event{}, err
	}
	if len(items) == 0 {
		return Event{}, ErrNotFound
	}
	return items[0], nil
}

func (s *PgStore) queryEvents(ctx context.Context, sel sq.SelectBuilder) ([]Event, error) {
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

func scanEvent(row pgx.CollectableRow) (Event, error) {
	var (
		e                  Event
		kind               string
		occurred, received time.Time
		form               []byte
	)
	if err := row.Scan(&e.ID, &e.SessionID, &kind, &occurred, &received, &e.URL,
		&e.Host, &e.Path, &e.PathPattern, &e.IsSensitive, &form, &e.Seq); err != nil {
		return Event{}, err
	}
	e.Kind = Kind(kind)
	e.OccurredAt = wiretime.New(occurred)
	e.ReceivedAt = wiretime.New(received)
	if len(form) > 0 {
		if err := json.Unmarshal(form, &e.Form); err != nil {
			return Event{}, err
		}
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
func (s *PgStore) Facets(ctx context.Context, f EventFilter) (Facets, error) {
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
