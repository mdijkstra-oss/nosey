package main

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/event"
	"github.com/mdijkstra-oss/nosey/backend/internal/pgtest"
)

// SQL cannot share a Go type, so the CHECK repeats event.Kinds. The kind
// filters repeat them in a struct tag, which the spec shows.
func TestEveryKindEnumMatchesTheDatabaseCheck(t *testing.T) {
	// 📦 Given the migrated database, the committed OpenAPI document and the Go kinds
	db := pgtest.Open(t)
	var check string
	err := db.Owner.QueryRow(context.Background(), `
		SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE conrelid = 'audit_events'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%(kind%'`).Scan(&check)
	if err != nil {
		t.Fatalf("kind check: %v", err)
	}
	raw, err := os.ReadFile(specFile)
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]struct {
			Parameters []struct {
				Name   string
				Schema struct{ Items struct{ Enum []string } }
			}
		}
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, k := range event.Kinds {
		want = append(want, string(k))
	}
	slices.Sort(want)

	// ⚡ When the kinds of the check and of every kind filter are collected
	var sqlKinds []string
	for _, m := range regexp.MustCompile(`'([^']+)'::text`).FindAllStringSubmatch(check, -1) {
		sqlKinds = append(sqlKinds, m[1])
	}
	slices.Sort(sqlKinds)
	filters := map[string][]string{}
	for path, methods := range spec.Paths {
		for _, op := range methods {
			for _, p := range op.Parameters {
				if p.Name == "kind" {
					filters[path] = slices.Sorted(slices.Values(p.Schema.Items.Enum))
				}
			}
		}
	}

	// ✅ Then the check and each filter list exactly the Go kinds
	if !slices.Equal(sqlKinds, want) {
		t.Errorf("the database allows %v, Go has %v", sqlKinds, want)
	}
	if len(filters) == 0 {
		t.Error("no kind filter in the spec")
	}
	for path, kinds := range filters {
		if !slices.Equal(kinds, want) {
			t.Errorf("%s kind = %v, Go has %v", path, kinds, want)
		}
	}
}
