// Package migrations embeds the goose migrations and the grants (BACKEND.md, Database schema).
package migrations

import "embed"

//go:embed 0*.sql
var FS embed.FS

// Grants is not a goose migration: it runs at every start, so drifted grants are reset.
//
//go:embed grants.sql
var Grants string
