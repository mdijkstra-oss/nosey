package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/pgtest"
)

// The kind values live in the SQL CHECK, in each event union and in each kind
// filter. The spec holds all of them, so one comparison covers them all.
func TestEveryKindEnumMatchesTheDatabaseCheck(t *testing.T) {
	// 📦 Given the migrated database and the committed OpenAPI document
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
	var spec any
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}

	// ⚡ When the kinds of the check, of every event union and of every kind filter are collected
	var sqlKinds []string
	for _, m := range regexp.MustCompile(`'([^']+)'::text`).FindAllStringSubmatch(check, -1) {
		sqlKinds = append(sqlKinds, m[1])
	}
	slices.Sort(sqlKinds)
	enums := map[string][]string{}
	collectKindEnums(spec, "", enums)

	// ✅ Then each lists exactly the kinds of the check
	if len(sqlKinds) == 0 || len(enums) == 0 {
		t.Fatalf("check %q, %d enums", check, len(enums))
	}
	for where, kinds := range enums {
		if !slices.Equal(kinds, sqlKinds) {
			t.Errorf("%s = %v, the database allows %v", where, kinds, sqlKinds)
		}
	}
}

// collectKindEnums finds the mapping of each union on kind, and the enum of
// each kind parameter.
func collectKindEnums(node any, path string, out map[string][]string) {
	switch n := node.(type) {
	case map[string]any:
		if d, ok := n["discriminator"].(map[string]any); ok && d["propertyName"] == "kind" {
			mapping, _ := d["mapping"].(map[string]any)
			kinds := slices.Sorted(maps.Keys(mapping))
			out[path+"/discriminator"] = kinds
		}
		if schema, ok := n["schema"].(map[string]any); ok && n["name"] == "kind" {
			if e := enumOf(schema); e != nil {
				out[path] = e
			}
		}
		for key, v := range n {
			collectKindEnums(v, path+"/"+key, out)
		}
	case []any:
		for i, v := range n {
			collectKindEnums(v, fmt.Sprintf("%s/%d", path, i), out)
		}
	}
}

func enumOf(schema map[string]any) []string {
	if items, ok := schema["items"].(map[string]any); ok {
		schema = items
	}
	values, _ := schema["enum"].([]any)
	var out []string
	for _, v := range values {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out
}
