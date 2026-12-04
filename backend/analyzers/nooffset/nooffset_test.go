package nooffset_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/mdijkstra-oss/nosey/backend/analyzers/nooffset"
)

func TestAnalyzerMatchesWantComments(t *testing.T) {
	// 📦 Given SQL strings and squirrel builders with and without an offset, each bad line marked with a want comment
	dir := analysistest.TestData()

	// ⚡ When the analyzer runs over them
	results := analysistest.Run(t, dir, nooffset.Analyzer, "a")

	// ✅ Then every package ran without error; analysistest has already matched each diagnostic to its want comment
	for _, r := range results {
		if r.Err != nil {
			t.Errorf("%s: %v", r.Pass.Pkg.Path(), r.Err)
		}
	}
}
