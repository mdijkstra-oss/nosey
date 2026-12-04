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
	sel := psql.Select(sessionColumns).From("sessions").
		OrderBy("started_at DESC", "session_id DESC").Limit(uint64(q.Limit + 1))
	switch live, ended := q.wants(StatusLive), q.wants(StatusEnded); {
	case live && !ended:
		sel = sel.Where(sq.Eq{"ended_at": nil})
	case ended && !live:
		sel = sel.Where(sq.NotEq{"ended_at": nil})
	}
	if !q.From.IsZero() {
		sel = sel.Where(sq.GtOrEq{"started_at": q.From})
	}
	if !q.To.IsZero() {
		sel = sel.Where(sq.Lt{"started_at": q.To})
	}
	if q.Cursor != "" {
		c, err := DecodeCursor(q.Cursor)
		if err != nil {
			return SessionsPage{}, err
		}
		sel = sel.Where(sq.Expr("(started_at, session_id) < (?, ?)", c.At, c.Key))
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
	page := SessionsPage{Items: items}
	if len(items) > q.Limit {
		page.Items = items[:q.Limit]
		next := sessionCursor(page.Items[q.Limit-1])
		page.NextCursor = &next
	}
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
	if q.Cursor != "" {
		c, err := decodeEventCursor(q.Cursor)
		if err != nil {
			return EventsPage{}, err
		}
		sel = sel.Where(sq.Expr("(occurred_at, id) "+cmp+" (?, ?::uuid)", c.At, c.Key))
	}
	items, err := s.queryEvents(ctx, sel)
	if err != nil {
		return EventsPage{}, err
	}
	headCursor := SeqCursor(head)
	page := EventsPage{Items: items, HeadCursor: &headCursor}
	if len(items) > q.Limit {
		page.Items = items[:q.Limit]
		next := eventCursor(page.Items[q.Limit-1])
		page.NextCursor = &next
	}
	return page, nil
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

// Facets runs one GROUP BY per facet in one round trip. Each facet leaves out
// its own filter, so a checked value does not hide the other values of its group.
func (s *PgStore) Facets(ctx context.Context, f EventFilter) (Facets, error) {
	batch := &pgx.Batch{}
	for _, facet := range allFacets {
		col := string(facet)
		sql, args, err := psql.Select(col, "count(*)").From("audit_events").Where(f.where(facet)).
			GroupBy(col).OrderBy("count(*) DESC", col).Limit(maxFacetValues).ToSql()
		if err != nil {
			return Facets{}, err
		}
		batch.Queue(sql, args...)
	}
	results := s.pool.SendBatch(ctx, batch)
	defer results.Close()

	out := Facets{}
	var err error
	if out.Kind, err = collectFacet[string](results); err != nil {
		return Facets{}, err
	}
	if out.Host, err = collectFacet[string](results); err != nil {
		return Facets{}, err
	}
	if out.PathPattern, err = collectFacet[string](results); err != nil {
		return Facets{}, err
	}
	if out.IsSensitive, err = collectFacet[bool](results); err != nil {
		return Facets{}, err
	}
	if out.SessionID, err = collectFacet[string](results); err != nil {
		return Facets{}, err
	}
	return out, nil
}

func collectFacet[T string | bool](results pgx.BatchResults) ([]FacetValue[T], error) {
	rows, err := results.Query()
	if err != nil {
		return nil, err
	}
	values, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (FacetValue[T], error) {
		var v FacetValue[T]
		err := row.Scan(&v.Value, &v.Count)
		return v, err
	})
	if values == nil && err == nil {
		values = []FacetValue[T]{}
	}
	return values, err
}
