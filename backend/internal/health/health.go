// Package health answers the liveness check of the Scaleway container.
package health

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// Check answers 200 while the process runs. It does not check Postgres: a
// restart cannot fix a database outage, so a failing check would only restart
// containers in a loop.
type Check struct{}

func New() Check { return Check{} }

func (Check) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "health",
		Method:        http.MethodGet,
		Path:          "/healthz",
		DefaultStatus: http.StatusOK,
	}, func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
}
