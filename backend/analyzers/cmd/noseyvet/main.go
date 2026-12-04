// Command noseyvet runs the nosey analyzers. Use it through go vet:
//
//	go build -o bin/noseyvet ./analyzers/cmd/noseyvet
//	go vet -vettool=$PWD/bin/noseyvet ./...
package main

import (
	"golang.org/x/tools/go/analysis/multichecker"

	"github.com/mdijkstra-oss/nosey/backend/analyzers/givenwhenthen"
	"github.com/mdijkstra-oss/nosey/backend/analyzers/nooffset"
)

func main() {
	multichecker.Main(givenwhenthen.Analyzer, nooffset.Analyzer)
}
