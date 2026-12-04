package a

import sq "github.com/Masterminds/squirrel"

type pager struct{}

func (pager) Offset(n uint64) pager { return pager{} }

func builders() {
	_ = sq.Select("id").Limit(10)
	_ = sq.Select("id").Limit(10).Offset(20) // want "SQL offset clause"
	_ = pager{}.Offset(20)
}
