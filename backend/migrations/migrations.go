// Package migrations embeds the one schema file (BACKEND.md, Database schema).
// It is idempotent and runs at every start, so drifted grants are reset.
package migrations

import _ "embed"

//go:embed schema.sql
var Schema string
