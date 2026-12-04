package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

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
	var w sqlWhere
	switch live, ended := q.wants(StatusLive), q.wants(StatusEnded); {
	case live && !ended:
		w.add("ended_at IS NULL")
	case ended && !live:
		w.add("ended_at IS NOT NULL")
	}
	if !q.From.IsZero() {
		w.add("started_at >= " + w.arg(q.From))
	}
	if !q.To.IsZero() {
		w.add("started_at < " + w.arg(q.To))
	}
	if q.Cursor != "" {
		c, err := DecodeCursor(q.Cursor)
		if err != nil {
			return SessionsPage{}, err
		}
		w.add("(started_at, session_id) < (" + w.arg(c.At) + ", " + w.arg(c.Key) + ")")
	}
	sql := "SELECT " + sessionColumns + " FROM sessions" + w.String() +
		" ORDER BY started_at DESC, session_id DESC LIMIT " + w.arg(q.Limit+1)

	rows, err := s.pool.Query(ctx, sql, w.args...)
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
	var w sqlWhere
	q.apply(&w, FacetNone)
	cmp, dir := "<", "DESC"
	if q.Order == OrderAsc {
		cmp, dir = ">", "ASC"
	}
	if q.Cursor != "" {
		c, err := decodeEventCursor(q.Cursor)
		if err != nil {
			return EventsPage{}, err
		}
		w.add("(occurred_at, id) " + cmp + " (" + w.arg(c.At) + ", " + w.arg(c.Key) + "::uuid)")
	}
	sql := "SELECT " + eventColumns + " FROM audit_events" + w.String() +
		" ORDER BY occurred_at " + dir + ", id " + dir + " LIMIT " + w.arg(q.Limit+1)

	items, err := s.queryEvents(ctx, sql, w.args)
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
	var w sqlWhere
	f.apply(&w, FacetNone)
	w.add("seq > " + w.arg(after))
	sql := "SELECT " + eventColumns + " FROM audit_events" + w.String() +
		" ORDER BY seq ASC LIMIT " + w.arg(limit)
	return s.queryEvents(ctx, sql, w.args)
}

func (s *PgStore) Event(ctx context.Context, id string) (Event, error) {
	key, err := uuid.Parse(id)
	if err != nil {
		return Event{}, ErrNotFound
	}
	items, err := s.queryEvents(ctx, "SELECT "+eventColumns+" FROM audit_events WHERE id = $1::uuid", []any{key.String()})
	if err != nil {
		return Event{}, err
	}
	if len(items) == 0 {
		return Event{}, ErrNotFound
	}
	return items[0], nil
}

func (s *PgStore) queryEvents(ctx context.Context, sql string, args []any) ([]Event, error) {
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
		var w sqlWhere
		f.apply(&w, facet)
		col := string(facet)
		sql := "SELECT " + col + ", count(*) FROM audit_events" + w.String() +
			" GROUP BY " + col + " ORDER BY count(*) DESC, " + col + " LIMIT " + strconv.Itoa(maxFacetValues)
		batch.Queue(sql, w.args...)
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
