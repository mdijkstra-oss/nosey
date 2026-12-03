package logs_test

import (
	"net/url"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/logs"
	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

func TestParseEventQueryRefusesBadValues(t *testing.T) {
	cases := []string{
		"kind=click",
		"is_sensitive=yes",
		"limit=0",
		"limit=501",
		"limit=ten",
		"order=up",
		"cursor=not-a-cursor",
		"cursor=" + logs.Cursor{At: time.Now(), Key: "not-a-uuid"}.Encode(),
		"from=yesterday",
	}
	for _, q := range cases {
		t.Run(q, func(t *testing.T) {
			// 📦 Given a query with one bad value
			values, _ := url.ParseQuery(q)

			// ⚡ When it is parsed
			_, err := logs.ParseEventQuery(values)

			// ✅ Then it is refused
			if err == nil {
				t.Error("accepted")
			}
		})
	}
}

func TestParseEventQueryDefaults(t *testing.T) {
	// 📦 Given a query with repeated filters and nothing else
	values, _ := url.ParseQuery("kind=navigation&kind=form_submitted&is_sensitive=true")

	// ⚡ When it is parsed
	q, err := logs.ParseEventQuery(values)

	// ✅ Then it is newest first, 100 rows, both kinds, sensitive only
	if err != nil {
		t.Fatal(err)
	}
	if q.Order != logs.OrderDesc || q.Limit != 100 || len(q.Filter.Kinds) != 2 || len(q.Filter.Sensitive) != 1 || !q.Filter.Sensitive[0] {
		t.Errorf("query = %+v", q)
	}
}

func TestFilterMatches(t *testing.T) {
	at := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	e := logs.Event{
		SessionID: "s1", Kind: logs.KindNavigation, Host: "shop.example.com",
		PathPattern: "/checkout", IsSensitive: true, OccurredAt: platform.NewTimestamp(at),
	}
	before, after := at.Add(-time.Minute), at.Add(time.Minute)
	cases := []struct {
		name   string
		filter logs.EventFilter
		want   bool
	}{
		{"no filter", logs.EventFilter{}, true},
		{"one of two kinds", logs.EventFilter{Kinds: []string{"form_submitted", "navigation"}}, true},
		{"other session", logs.EventFilter{SessionIDs: []string{"s2"}}, false},
		{"other host", logs.EventFilter{Hosts: []string{"a.example"}}, false},
		{"not sensitive only", logs.EventFilter{Sensitive: []bool{false}}, false},
		{"inside the range", logs.EventFilter{From: &at, To: &after}, true},
		{"to is exclusive", logs.EventFilter{From: &before, To: &at}, false},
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
	got, err := logs.DecodeCursor(c)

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
	in := logs.Cursor{At: time.Date(2026, 12, 3, 12, 0, 5, 123456000, time.UTC), Key: "s|with|bars"}

	// ⚡ When it is encoded and decoded
	out, err := logs.DecodeCursor(in.Encode())

	// ✅ Then nothing is lost
	if err != nil || !out.At.Equal(in.At) || out.Key != in.Key {
		t.Errorf("got %+v (%v), want %+v", out, err, in)
	}
}
