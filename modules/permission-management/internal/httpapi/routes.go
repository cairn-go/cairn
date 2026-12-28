// Package httpapi serves permission-management over HTTP.
package httpapi

import (
	"context"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/modules/permission-management/contracts"
)

// A Provider designates a role or a user in a query.
type Provider struct {
	ProviderName string    `query:"providerName" required:"true" enum:"R,U" doc:"R for a role, U for a user"`
	ProviderKey  uuid.UUID `query:"providerKey" required:"true" doc:"The id of the role or of the user"`
}

type permissionsOutput struct {
	Body contracts.GetPermissionListResultDto
}

type updatePermissionsInput struct {
	Provider
	Body contracts.UpdatePermissionsDto
}

type rolesOutput struct {
	Body ddd.ListResultDto[contracts.RoleLookupDto]
}

type usersOutput struct {
	Body ddd.PagedResultDto[contracts.UserLookupDto]
}

// Routes registers the module's operations.
func Routes(permissions contracts.PermissionAppService) func(huma.API) {
	return func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "permissions-get", Method: http.MethodGet, Path: "/permissions"},
			func(ctx context.Context, input *Provider) (*permissionsOutput, error) {
				list, err := permissions.Get(ctx, input.ProviderName, input.ProviderKey)
				if err != nil {
					return nil, err
				}
				return &permissionsOutput{Body: list}, nil
			})
		huma.Register(api, huma.Operation{OperationID: "permissions-update", Method: http.MethodPut, Path: "/permissions"},
			func(ctx context.Context, input *updatePermissionsInput) (*struct{}, error) {
				return nil, permissions.Update(ctx, input.ProviderName, input.ProviderKey, input.Body)
			})
		huma.Register(api, huma.Operation{OperationID: "roles-get-list", Method: http.MethodGet, Path: "/roles"},
			func(ctx context.Context, _ *struct{}) (*rolesOutput, error) {
				roles, err := permissions.GetRoles(ctx)
				if err != nil {
					return nil, err
				}
				return &rolesOutput{Body: roles}, nil
			})
		huma.Register(api, huma.Operation{OperationID: "users-get-list", Method: http.MethodGet, Path: "/users"},
			func(ctx context.Context, input *contracts.GetUserLookupListInput) (*usersOutput, error) {
				page, err := permissions.GetUsers(ctx, *input)
				if err != nil {
					return nil, err
				}
				return &usersOutput{Body: page}, nil
			})
	}
}
