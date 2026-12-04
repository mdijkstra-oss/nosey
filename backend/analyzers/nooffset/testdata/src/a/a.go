package a

import "fmt"

const keyset = "SELECT id FROM audit_events WHERE (occurred_at, id) < ($1, $2) ORDER BY occurred_at DESC LIMIT $3"

const upper = "SELECT id FROM audit_events ORDER BY occurred_at LIMIT 10 OFFSET 20" // want "use keyset pagination"

const lower = "select id from t limit $1 offset $2" // want "use keyset pagination"

func page(n int) string {
	return fmt.Sprintf("SELECT id FROM t LIMIT 10 offset %d", n) // want "use keyset pagination"
}

const prose = "the offset of the cursor in the page"

var _ = []string{keyset, upper, lower, prose, page(1)}
