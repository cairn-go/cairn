// Package httpapi serves account over HTTP: the current user in the API and, outside
// of it, the addresses that browsers visit to sign in and out.
package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/modules/account/contracts"
)

type currentUserOutput struct {
	Body contracts.CurrentUserDto
}

// Routes registers the operations of the module.
func Routes(currentUser contracts.CurrentUserAppService) func(huma.API) {
	return func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "current-user-get", Method: http.MethodGet, Path: "/current-user"},
			func(ctx context.Context, _ *struct{}) (*currentUserOutput, error) {
				user, err := currentUser.Get(ctx)
				if err != nil {
					return nil, err
				}
				return &currentUserOutput{Body: user}, nil
			})
	}
}
