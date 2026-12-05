package main

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"
)

// The three routes embed one Go struct (dashboard.EventFilter). The spec shows
// the result, so a route with its own copy of a filter fails here.
func TestEveryEventRouteTakesTheSameFilters(t *testing.T) {
	// 📦 Given the committed OpenAPI document and the parameters that page or order a route
	paging := []string{"order", "cursor", "limit", "after"}
	routes := []string{"/v1/events", "/v1/events/stream", "/v1/events/facets"}
	raw, err := os.ReadFile(specFile)
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]struct {
			Get struct{ Parameters []map[string]any }
		}
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}

	// ⚡ When the filters of each route are collected
	filters := map[string]map[string]map[string]any{}
	for _, route := range routes {
		filters[route] = map[string]map[string]any{}
		for _, p := range spec.Paths[route].Get.Parameters {
			name, _ := p["name"].(string)
			if p["in"] == "query" && !slices.Contains(paging, name) {
				filters[route][name] = p
			}
		}
	}

	// ✅ Then each route has filters, and each route defines them the same way
	for _, route := range routes {
		if len(filters[route]) == 0 {
			t.Errorf("%s has no filter in the spec", route)
		}
		if !reflect.DeepEqual(filters[route], filters[routes[0]]) {
			t.Errorf("%s and %s do not take the same filters", route, routes[0])
		}
	}
}
