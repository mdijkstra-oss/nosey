// Command givenwhenthen runs the givenwhenthen analyzer. Use it through go vet:
//
//	go build -o bin/givenwhenthen ./analyzers/cmd/givenwhenthen
//	go vet -vettool=$PWD/bin/givenwhenthen ./...
package main

import (
	"golang.org/x/tools/go/analysis/singlechecker"

	"github.com/mdijkstra-oss/nosey/backend/analyzers/givenwhenthen"
)

func main() {
	singlechecker.Main(givenwhenthen.Analyzer)
}
