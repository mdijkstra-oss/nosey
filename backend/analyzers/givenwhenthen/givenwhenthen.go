// Package givenwhenthen checks the test layout rule of ARCHITECTURE.md (Testing):
// every test body has "// 📦 Given …", "// ⚡ When …" and "// ✅ Then …" in
// that order, each with a description. When and Then have a statement under
// them. Given can have none: in a table test the input comes from the row. Before Then,
// only t.Fatal and t.Fatalf may appear, to stop on a setup error. After Then,
// only assertions may appear.
package givenwhenthen

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

var Analyzer = &analysis.Analyzer{
	Name: "givenwhenthen",
	Doc:  "check that tests follow the 📦 Given / ⚡ When / ✅ Then layout",
	URL:  "https://github.com/mdijkstra-oss/nosey/blob/main/architecture/ARCHITECTURE.md#testing",
	Run:  run,
}

type section int

const (
	given section = iota
	when
	then
)

var markerPrefixes = [...]string{given: "📦 Given", when: "⚡ When", then: "✅ Then"}

// assertionMethods are the testing.TB methods that count as an assertion.
var assertionMethods = map[string]bool{
	"Error": true, "Errorf": true, "Fatal": true, "Fatalf": true, "Fail": true, "FailNow": true,
}

// setupGuards stop the test on a setup error, so they may also come before Then.
var setupGuards = map[string]bool{"Fatal": true, "Fatalf": true}

type marker struct {
	sec  section
	pos  token.Pos
	desc string
}

// fn is a test function or a closure inside one.
type fn struct {
	body    *ast.BlockStmt
	markers []marker
	nested  []*fn
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if !strings.HasSuffix(pass.Fset.Position(file.Pos()).Filename, "_test.go") {
			continue
		}
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil || !isTestFunc(pass, fd) {
				continue
			}
			root := buildTree(fd.Body, file.Comments)
			checked := 0
			walkInnermost(root, func(f *fn) {
				checked++
				checkFunc(pass, f)
			})
			if checked == 0 {
				pass.Reportf(fd.Name.Pos(), "test %s has no 📦 Given / ⚡ When / ✅ Then markers", fd.Name.Name)
			}
		}
	}
	return nil, nil
}

func isTestFunc(pass *analysis.Pass, fd *ast.FuncDecl) bool {
	name := fd.Name.Name
	if fd.Recv != nil || !strings.HasPrefix(name, "Test") || name == "TestMain" {
		return false
	}
	params := fd.Type.Params.List
	return len(params) == 1 && isTestingType(pass.TypesInfo.TypeOf(params[0].Type))
}

func isTestingType(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "testing" {
		return false
	}
	switch named.Obj().Name() {
	case "T", "B", "F", "TB":
		return true
	}
	return false
}

// buildTree finds every closure and gives each the markers that are in its
// body but not in a closure nested in it.
func buildTree(body *ast.BlockStmt, comments []*ast.CommentGroup) *fn {
	root := &fn{body: body}
	var collect func(parent *fn, n ast.Node)
	collect = func(parent *fn, n ast.Node) {
		ast.Inspect(n, func(c ast.Node) bool {
			if lit, ok := c.(*ast.FuncLit); ok && c != n {
				child := &fn{body: lit.Body}
				parent.nested = append(parent.nested, child)
				collect(child, lit.Body)
				return false
			}
			return true
		})
	}
	collect(root, body)

	for _, cg := range comments {
		for _, c := range cg.List {
			m, ok := parseMarker(c)
			if !ok || c.Pos() < body.Lbrace || c.End() > body.Rbrace {
				continue
			}
			owner := innermostOwner(root, c.Pos())
			owner.markers = append(owner.markers, m)
		}
	}
	return root
}

func innermostOwner(f *fn, pos token.Pos) *fn {
	for _, n := range f.nested {
		if pos > n.body.Lbrace && pos < n.body.Rbrace {
			return innermostOwner(n, pos)
		}
	}
	return f
}

// walkInnermost visits each function that has markers and no nested function with markers.
func walkInnermost(f *fn, visit func(*fn)) bool {
	nestedHasMarkers := false
	for _, n := range f.nested {
		if walkInnermost(n, visit) {
			nestedHasMarkers = true
		}
	}
	if len(f.markers) > 0 && !nestedHasMarkers {
		visit(f)
	}
	return len(f.markers) > 0 || nestedHasMarkers
}

func parseMarker(c *ast.Comment) (marker, bool) {
	text := strings.TrimPrefix(c.Text, "//")
	text = strings.ReplaceAll(text, "\uFE0F", "")
	text = strings.TrimSpace(text)
	for sec, prefix := range markerPrefixes {
		if rest, ok := strings.CutPrefix(text, prefix); ok {
			return marker{sec: section(sec), pos: c.Pos(), desc: strings.TrimSpace(rest)}, true
		}
	}
	return marker{}, false
}

func checkFunc(pass *analysis.Pass, f *fn) {
	if !checkMarkers(pass, f) {
		return
	}
	sections := map[section][]ast.Stmt{}
	for _, stmt := range f.body.List {
		sec, ok := sectionOf(f.markers, stmt.Pos())
		if !ok {
			pass.Reportf(stmt.Pos(), "code before 📦 Given")
			continue
		}
		for _, m := range f.markers {
			if m.pos > stmt.Pos() && m.pos < stmt.End() {
				pass.Reportf(m.pos, "marker must be at the top level of the test body, not inside a statement")
			}
		}
		sections[sec] = append(sections[sec], stmt)
	}
	for _, m := range f.markers {
		if m.sec != given && len(sections[m.sec]) == 0 {
			pass.Reportf(m.pos, "%s has no statement under it", markerPrefixes[m.sec])
		}
	}
	for _, sec := range []section{given, when} {
		for _, stmt := range sections[sec] {
			reportAssertions(pass, stmt)
		}
	}
	for _, stmt := range sections[then] {
		if !isAssertionOnly(pass, stmt) {
			pass.Reportf(stmt.Pos(), "only assertions after ✅ Then (t.Error*, t.Fatal*, or if … { t.Fatal… })")
		}
	}
}

// checkMarkers reports a missing, repeated, empty or misordered marker.
func checkMarkers(pass *analysis.Pass, f *fn) bool {
	ok := true
	seen := map[section]bool{}
	for i, m := range f.markers {
		if seen[m.sec] {
			pass.Reportf(m.pos, "%s appears more than once", markerPrefixes[m.sec])
			ok = false
		}
		seen[m.sec] = true
		if m.desc == "" {
			pass.Reportf(m.pos, "%s needs a description on the same line", markerPrefixes[m.sec])
		}
		if i > 0 && m.sec < f.markers[i-1].sec {
			pass.Reportf(m.pos, "markers must be in the order 📦 Given, ⚡ When, ✅ Then")
			ok = false
		}
	}
	for sec, prefix := range markerPrefixes {
		if !seen[section(sec)] {
			pass.Reportf(f.body.Lbrace, "missing %s marker", prefix)
			ok = false
		}
	}
	return ok
}

func sectionOf(markers []marker, pos token.Pos) (section, bool) {
	var found *marker
	for i := range markers {
		if markers[i].pos < pos {
			found = &markers[i]
		}
	}
	if found == nil {
		return 0, false
	}
	return found.sec, true
}

func reportAssertions(pass *analysis.Pass, n ast.Node) {
	ast.Inspect(n, func(c ast.Node) bool {
		if call, ok := c.(*ast.CallExpr); ok && isAssertionCall(pass, call) && !isSetupGuard(call) {
			pass.Reportf(call.Pos(), "assertion before ✅ Then (only t.Fatal and t.Fatalf may stop the test on a setup error)")
		}
		return true
	})
}

func isSetupGuard(call *ast.CallExpr) bool {
	return setupGuards[call.Fun.(*ast.SelectorExpr).Sel.Name]
}

func isAssertionCall(pass *analysis.Pass, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !assertionMethods[sel.Sel.Name] {
		return false
	}
	return isTestingType(pass.TypesInfo.TypeOf(sel.X))
}

// isAssertionOnly accepts an assertion call, or an if or a loop whose bodies hold assertions only.
func isAssertionOnly(pass *analysis.Pass, stmt ast.Stmt) bool {
	switch s := stmt.(type) {
	case *ast.ExprStmt:
		call, ok := s.X.(*ast.CallExpr)
		return ok && isAssertionCall(pass, call)
	case *ast.IfStmt:
		if !blockAssertionOnly(pass, s.Body) {
			return false
		}
		return s.Else == nil || isAssertionOnly(pass, s.Else)
	case *ast.BlockStmt:
		return blockAssertionOnly(pass, s)
	case *ast.RangeStmt:
		return blockAssertionOnly(pass, s.Body)
	case *ast.ForStmt:
		return blockAssertionOnly(pass, s.Body)
	}
	return false
}

func blockAssertionOnly(pass *analysis.Pass, b *ast.BlockStmt) bool {
	if len(b.List) == 0 {
		return false
	}
	for _, s := range b.List {
		if !isAssertionOnly(pass, s) {
			return false
		}
	}
	return true
}
