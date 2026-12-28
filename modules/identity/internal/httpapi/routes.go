// Package httpapi serves identity over HTTP.
package httpapi

import (
	"context"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/modules/identity/contracts"
)

// Routes registers the module's operations.
func Routes(users contracts.UserAppService, roles contracts.RoleAppService) func(huma.API) {
	return func(api huma.API) {
		registerUsers(api, users)
		registerRoles(api, roles)
	}
}

type usersOutput struct {
	Body ddd.PagedResultDto[contracts.UserDto]
}

type userOutput struct {
	Body contracts.UserDto
}

type updateUserRolesInput struct {
	ID   uuid.UUID `path:"id"`
	Body contracts.UpdateUserRolesDto
}

func registerUsers(api huma.API, users contracts.UserAppService) {
	huma.Register(api, huma.Operation{OperationID: "users-get-list", Method: http.MethodGet, Path: "/users"},
		func(ctx context.Context, input *contracts.GetUserListInput) (*usersOutput, error) {
			page, err := users.GetList(ctx, *input)
			if err != nil {
				return nil, err
			}
			return &usersOutput{Body: page}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "users-get-assignable-roles", Method: http.MethodGet, Path: "/users/assignable-roles"},
		func(ctx context.Context, _ *struct{}) (*rolesOutput, error) {
			assignable, err := users.GetAssignableRoles(ctx)
			if err != nil {
				return nil, err
			}
			return &rolesOutput{Body: assignable}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "users-update-roles", Method: http.MethodPut, Path: "/users/{id}/roles"},
		func(ctx context.Context, input *updateUserRolesInput) (*userOutput, error) {
			user, err := users.UpdateRoles(ctx, input.ID, input.Body)
			if err != nil {
				return nil, err
			}
			return &userOutput{Body: user}, nil
		})
}

type rolesOutput struct {
	Body ddd.ListResultDto[contracts.RoleDto]
}

type roleOutput struct {
	Body contracts.RoleDto
}

type createRoleInput struct {
	Body contracts.CreateRoleDto
}

type updateRoleInput struct {
	ID   uuid.UUID `path:"id"`
	Body contracts.UpdateRoleDto
}

type roleIDInput struct {
	ID uuid.UUID `path:"id"`
}

func registerRoles(api huma.API, roles contracts.RoleAppService) {
	huma.Register(api, huma.Operation{OperationID: "roles-get-list", Method: http.MethodGet, Path: "/roles"},
		func(ctx context.Context, _ *struct{}) (*rolesOutput, error) {
			list, err := roles.GetList(ctx)
			if err != nil {
				return nil, err
			}
			return &rolesOutput{Body: list}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "roles-create", Method: http.MethodPost, Path: "/roles", DefaultStatus: http.StatusCreated},
		func(ctx context.Context, input *createRoleInput) (*roleOutput, error) {
			role, err := roles.Create(ctx, input.Body)
			if err != nil {
				return nil, err
			}
			return &roleOutput{Body: role}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "roles-update", Method: http.MethodPut, Path: "/roles/{id}"},
		func(ctx context.Context, input *updateRoleInput) (*roleOutput, error) {
			role, err := roles.Update(ctx, input.ID, input.Body)
			if err != nil {
				return nil, err
			}
			return &roleOutput{Body: role}, nil
		})
	huma.Register(api, huma.Operation{OperationID: "roles-delete", Method: http.MethodDelete, Path: "/roles/{id}"},
		func(ctx context.Context, input *roleIDInput) (*struct{}, error) {
			return nil, roles.Delete(ctx, input.ID)
		})
}
