// Package health answers the liveness check of the Scaleway container.
package health

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type Check struct{}

func New() Check { return Check{} }

// The handler makes no database call on purpose: the check shows that the
// process runs, not that its dependencies work.
func (Check) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "health",
		Method:        http.MethodGet,
		Path:          "/healthz",
		DefaultStatus: http.StatusOK,
	}, func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
}
