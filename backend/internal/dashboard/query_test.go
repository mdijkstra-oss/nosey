package dashboard_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/dashboard"
	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

// queryStore keeps the last query of each kind and answers with empty pages.
type queryStore struct {
	dashboard.Store
	events   dashboard.EventQuery
	sessions dashboard.SessionQuery
	facets   dashboard.EventFilter
}

func (s *queryStore) Events(_ context.Context, q dashboard.EventQuery) (dashboard.EventsPage, error) {
	s.events = q
	return dashboard.EventsPage{}, nil
}

func (s *queryStore) Sessions(_ context.Context, q dashboard.SessionQuery) (dashboard.SessionsPage, error) {
	s.sessions = q
	return dashboard.SessionsPage{}, nil
}

func (s *queryStore) Facets(_ context.Context, f dashboard.EventFilter) (dashboard.Facets, error) {
	s.facets = f
	return dashboard.Facets{}, nil
}

func get(h http.Handler, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.SetBasicAuth(testLogin.User, testLogin.Password)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func queryRouter(store *queryStore) http.Handler {
	return newRouter(dashboard.NewAPI(store, dashboard.NewHub(store, quietLog()), testLogin, quietLog()))
}

func TestQueriesRefuseBadValues(t *testing.T) {
	cases := []string{
		"/v1/events?kind=click",
		"/v1/events?is_sensitive=yes",
		"/v1/events?limit=0",
		"/v1/events?limit=501",
		"/v1/events?limit=ten",
		"/v1/events?order=up",
		"/v1/events?cursor=not-a-cursor",
		"/v1/events?cursor=" + dashboard.Cursor{At: time.Now(), Key: "not-a-uuid"}.Encode(),
		"/v1/events?from=yesterday",
		"/v1/events/facets?kind=click",
		"/v1/sessions?status=gone",
		"/v1/sessions?cursor=not-a-cursor",
	}
	for _, target := range cases {
		t.Run(target, func(t *testing.T) {
			// 📦 Given the dashboard routes
			h := queryRouter(&queryStore{})

			// ⚡ When a query with one bad value is sent
			rec := get(h, target)

			// ✅ Then it is refused with 422 problem details
			if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Type") != "application/problem+json" {
				t.Errorf("status %d, content type %q", rec.Code, rec.Header().Get("Content-Type"))
			}
		})
	}
}

func TestEventQueryDefaultsAndRepeatedKeys(t *testing.T) {
	// 📦 Given a query with repeated filters and nothing else, as the web sends it
	store := &queryStore{}
	h := queryRouter(store)

	// ⚡ When it is sent
	rec := get(h, "/v1/events?kind=navigation&kind=form_submitted&is_sensitive=true&host=a.example&host=b.example")
	q := store.events

	// ✅ Then it is newest first, 100 rows, both kinds, both hosts, sensitive only
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if q.Order != dashboard.OrderDesc || q.Limit != 100 || len(q.Kinds) != 2 || len(q.Hosts) != 2 ||
		len(q.Sensitive) != 1 || q.Sensitive[0] != "true" {
		t.Errorf("query = %+v", q)
	}
}

func TestEmptyPagesHaveEmptyItems(t *testing.T) {
	// 📦 Given a store with no rows
	h := queryRouter(&queryStore{})

	// ⚡ When both lists are read
	events := get(h, "/v1/events")
	sessions := get(h, "/v1/sessions")

	// ✅ Then items is an empty array, not null
	if events.Code != http.StatusOK || sessions.Code != http.StatusOK {
		t.Fatalf("status %d, %d", events.Code, sessions.Code)
	}
	for _, body := range []string{events.Body.String(), sessions.Body.String()} {
		if !strings.Contains(body, `"items":[]`) {
			t.Errorf("body = %s", body)
		}
	}
}

func TestFilterMatches(t *testing.T) {
	at := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	e := dashboard.Event{
		SessionID: "s1", Kind: dashboard.KindNavigation, Host: "shop.example.com",
		PathPattern: "/checkout", IsSensitive: true, OccurredAt: wiretime.New(at),
	}
	before, after := at.Add(-time.Minute), at.Add(time.Minute)
	cases := []struct {
		name   string
		filter dashboard.EventFilter
		want   bool
	}{
		{"no filter", dashboard.EventFilter{}, true},
		{"one of two kinds", dashboard.EventFilter{Kinds: []string{"form_submitted", "navigation"}}, true},
		{"other session", dashboard.EventFilter{SessionIDs: []string{"s2"}}, false},
		{"other host", dashboard.EventFilter{Hosts: []string{"a.example"}}, false},
		{"not sensitive only", dashboard.EventFilter{Sensitive: []string{"false"}}, false},
		{"inside the range", dashboard.EventFilter{From: at, To: after}, true},
		{"to is exclusive", dashboard.EventFilter{From: before, To: at}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given one event and a filter
			f := tc.filter

			// ⚡ When the filter is applied in memory
			got := f.Matches(e)

			// ✅ Then it agrees with the SQL rules: OR within a field, AND across fields
			if got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCursorDecodesTheFixtureCursor(t *testing.T) {
	// 📦 Given head_cursor from the events page fixture
	c := "MjAyNi0xMi0wM1QxMjowMDowNS4xMjBafDFiOWQ2YmNkLWJiZmQtNGIyZC05YjVkLWFiOGRmYmJkNGJlZA"

	// ⚡ When it is decoded
	got, err := dashboard.DecodeCursor(c)

	// ✅ Then it holds the time and id of the first item
	if err != nil {
		t.Fatal(err)
	}
	if !got.At.Equal(time.Date(2026, 12, 3, 12, 0, 5, 120e6, time.UTC)) || got.Key != "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed" {
		t.Errorf("cursor = %+v", got)
	}
}

func TestCursorKeepsMicroseconds(t *testing.T) {
	// 📦 Given a Postgres time with microseconds
	in := dashboard.Cursor{At: time.Date(2026, 12, 3, 12, 0, 5, 123456000, time.UTC), Key: "s|with|bars"}

	// ⚡ When it is encoded and decoded
	out, err := dashboard.DecodeCursor(in.Encode())

	// ✅ Then nothing is lost
	if err != nil || !out.At.Equal(in.At) || out.Key != in.Key {
		t.Errorf("got %+v (%v), want %+v", out, err, in)
	}
}
