// Package squirrel is a stub of github.com/Masterminds/squirrel for the analyzer test.
package squirrel

type SelectBuilder struct{}

func Select(columns ...string) SelectBuilder                         { return SelectBuilder{} }
func (b SelectBuilder) Limit(n uint64) SelectBuilder                 { return b }
func (b SelectBuilder) Offset(n uint64) SelectBuilder                { return b }
func (b SelectBuilder) Suffix(sql string, args ...any) SelectBuilder { return b }
