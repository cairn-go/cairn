// Package contracts holds what identity offers: to its HTTP API, the services
// named AppService, which check permissions; to other modules, those named
// IntegrationService, which do not.
package contracts

import (
	"context"
	"uuid"

	"github.com/cairn-go/cairn/ddd"
)

// UserAppService lets administrators see the users and give them roles. Each
// method requires the permission it names.
type UserAppService interface {
	// GetList returns one page of the users, with their roles (PermissionUsers).
	GetList(ctx context.Context, input GetUserListInput) (ddd.PagedResultDto[UserDto], error)
	// GetAssignableRoles returns the roles that the current user may give and
	// remove, sorted by name: those they hold, or all of them for a holder of the
	// role admin (PermissionUsersManageRoles).
	GetAssignableRoles(ctx context.Context) (ddd.ListResultDto[RoleDto], error)
	// UpdateRoles replaces the roles of a user (PermissionUsersManageRoles). It
	// refuses to give or remove a role that the current user may not assign, and
	// fails with a conflict when the user's roles are no longer the previous ones.
	UpdateRoles(ctx context.Context, id uuid.UUID, input UpdateUserRolesDto) (UserDto, error)
}

// UserIntegrationService is how other modules keep the users up to date and ask
// for their roles. It works for the application: it checks no permission and has no
// route.
type UserIntegrationService interface {
	// CreateOrUpdate makes the local user follow their account at the identity
	// provider. Only the account module calls it, at each sign-in.
	CreateOrUpdate(ctx context.Context, input CreateOrUpdateUserDto) (CreateOrUpdateUserResultDto, error)
	// AssignAdminRole gives a user the role admin, whoever the current user is. It
	// is for the first administrator, whom nobody else could appoint.
	AssignAdminRole(ctx context.Context, id uuid.UUID) error
	// Get returns a user, with their roles.
	Get(ctx context.Context, id uuid.UUID) (UserDto, error)
	// GetList returns one page of the users, with their roles.
	GetList(ctx context.Context, input GetUserListInput) (ddd.PagedResultDto[UserDto], error)
	// GetLookup returns the names and the emails of the users with these ids, in no
	// particular order, with one query however many they are. It fails with a not found
	// error when one of them does not exist.
	GetLookup(ctx context.Context, ids []uuid.UUID) ([]UserLookupDto, error)
	// GetRoleIDs returns the ids of a user's roles, none for an unknown user.
	GetRoleIDs(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error)
}

// UserDto is a user as administrators see them.
type UserDto struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email" doc:"Empty when the account has none"`
	Roles []RoleDto `json:"roles" nullable:"false" doc:"Sorted by name"`
}

// UserLookupDto is what another module shows of a user.
type UserLookupDto struct {
	ID   uuid.UUID
	Name string
	// Email is empty when the account has none.
	Email string
}

// GetUserListInput asks for one page of the users, sorted by name by default.
// They can also be sorted by email and createdAt.
type GetUserListInput struct {
	ddd.PagedAndSortedResultRequestDto
	Filter string `query:"filter" maxLength:"256" doc:"Text that the name or the email contains, whatever its case"`
}

// UpdateUserRolesDto gives the roles that a user has from now on.
type UpdateUserRolesDto struct {
	RoleIDs []uuid.UUID `json:"roleIds" nullable:"false" maxItems:"1000" doc:"Every role of the user, those they keep included"`
	// PreviousRoleIDs are the roles from which the caller made the change.
	PreviousRoleIDs []uuid.UUID `json:"previousRoleIds" nullable:"false" maxItems:"1000" doc:"The roles of the user when the caller read them: when they have changed since, nothing is saved"`
}

// CreateOrUpdateUserDto is an account at the identity provider.
type CreateOrUpdateUserDto struct {
	// Subject identifies the account: it is the sub claim, which never changes.
	Subject string
	Name    string
	// Email is empty when the account has none.
	Email string
}

// CreateOrUpdateUserResultDto tells which user follows the account.
type CreateOrUpdateUserResultDto struct {
	ID uuid.UUID
	// Created is true at the first sign-in of the account.
	Created bool
}
