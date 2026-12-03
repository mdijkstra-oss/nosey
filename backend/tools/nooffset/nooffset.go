// Package nooffset reports SQL OFFSET in string literals. Pagination is keyset
// only (BACKEND.md, Query rules): an OFFSET query reads and discards every
// skipped row, so it gets slower with depth.
package nooffset

import (
	"go/ast"
	"go/token"
	"regexp"
	"strconv"

	"golang.org/x/tools/go/analysis"
)

var Analyzer = &analysis.Analyzer{
	Name: "nooffset",
	Doc:  "report an SQL offset clause; use keyset pagination",
	URL:  "https://github.com/mdijkstra-oss/nosey/blob/main/architecture/BACKEND.md#query-rules",
	Run:  run,
}

var (
	// upper matches OFFSET written as SQL usually is, wherever it sits in a fragment.
	upper = regexp.MustCompile(`\bOFFSET\b`)
	// lower catches lower-case SQL by what follows the keyword: a number, a placeholder or a format verb.
	lower = regexp.MustCompile(`(?i)\boffset\s+(\d+|\$\d+|\?|@\w+|:\w+|%[dsv])`)
)

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			if upper.MatchString(s) || lower.MatchString(s) {
				pass.Reportf(lit.Pos(), "SQL offset clause: use keyset pagination ((sort key, id) < cursor)")
			}
			return true
		})
	}
	return nil, nil
}
