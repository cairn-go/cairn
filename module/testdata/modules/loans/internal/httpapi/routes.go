// Package httpapi serves loans over HTTP.
package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/module/testdata/modules/loans/contracts"
)

type availableOutput struct {
	Body []string
}

// Routes registers the module's operations.
func Routes(loans contracts.LoanAppService) func(huma.API) {
	return func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "list-available", Method: http.MethodGet, Path: "/available"},
			func(ctx context.Context, _ *struct{}) (*availableOutput, error) {
				titles, err := loans.Available(ctx)
				if err != nil {
					return nil, err
				}
				return &availableOutput{Body: titles}, nil
			})
	}
}
