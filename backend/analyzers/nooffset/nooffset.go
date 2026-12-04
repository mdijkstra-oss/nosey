// Package nooffset reports SQL OFFSET in string literals and squirrel Offset calls. Pagination is keyset
// only (BACKEND.md, Query rules): an OFFSET query reads and discards every
// skipped row, so it gets slower with depth.
package nooffset

import (
	"go/ast"
	"go/token"
	"regexp"
	"strconv"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

const squirrel = "github.com/Masterminds/squirrel"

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
			switch n := n.(type) {
			case *ast.BasicLit:
				if hasOffset(n) {
					pass.Reportf(n.Pos(), message)
				}
			case *ast.CallExpr:
				if fn := typeutil.Callee(pass.TypesInfo, n); fn != nil && fn.Name() == "Offset" &&
					fn.Pkg() != nil && fn.Pkg().Path() == squirrel {
					pass.Reportf(n.Pos(), message)
				}
			}
			return true
		})
	}
	return nil, nil
}

const message = "SQL offset clause: use keyset pagination ((sort key, id) < cursor)"

func hasOffset(lit *ast.BasicLit) bool {
	if lit.Kind != token.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	return err == nil && (upper.MatchString(s) || lower.MatchString(s))
}
