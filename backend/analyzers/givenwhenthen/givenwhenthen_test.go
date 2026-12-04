package givenwhenthen_test

import (
	"fmt"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/mdijkstra-oss/nosey/backend/analyzers/givenwhenthen"
)

func TestAnalyzerMatchesWantComments(t *testing.T) {
	// 📦 Given the testdata package with good and bad tests, each bad line marked with a want comment
	dir := analysistest.TestData()

	// ⚡ When the analyzer runs over it
	results := analysistest.Run(t, dir, givenwhenthen.Analyzer, "a")

	// ✅ Then every package ran without error; analysistest has already matched each diagnostic to its want comment
	for _, r := range results {
		if r.Err != nil {
			t.Errorf("%s: %v", r.Pass.Pkg.Path(), r.Err)
		}
	}
}

// collector stands in for *testing.T, so the expected diagnostic can be asserted under Then.
type collector struct{ errors []string }

func (c *collector) Errorf(format string, args ...any) {
	c.errors = append(c.errors, fmt.Sprintf(format, args...))
}

func TestAnalyzerReportsMarkerWithoutDescription(t *testing.T) {
	// 📦 Given a test whose Given marker has no description
	dir := analysistest.TestData()
	c := &collector{}

	// ⚡ When the analyzer runs over it
	analysistest.Run(c, dir, givenwhenthen.Analyzer, "nodesc")
	got := strings.Join(c.errors, "\n")

	// ✅ Then the only finding is the missing description, on the marker line
	if len(c.errors) != 1 || !strings.Contains(got, "nodesc_test.go:8") || !strings.Contains(got, "needs a description") {
		t.Fatalf("diagnostics:\n%s", got)
	}
}
