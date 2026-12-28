// Package contracts holds what permission-management offers: to its HTTP API,
// PermissionAppService, which checks permissions; to other modules,
// PermissionIntegrationService, which does not.
package contracts

import (
	"context"
	"uuid"

	"github.com/cairn-go/cairn/ddd"
)

// PermissionAppService lets administrators grant permissions to roles and users,
// which it calls providers, as ABP does. Every method requires PermissionGrant.
type PermissionAppService interface {
	// Get returns the permissions that the modules define, and which of them a role
	// or a user is granted.
	Get(ctx context.Context, providerName string, providerKey uuid.UUID) (GetPermissionListResultDto, error)
	// Update replaces the permissions granted to a role or a user. Granting one also
	// grants its ancestors, revoking one also revokes its descendants. It refuses to
	// grant or revoke a permission that the current user does not hold, unless they
	// have the role admin, and fails with a conflict when the grants are no longer
	// the previous ones.
	Update(ctx context.Context, providerName string, providerKey uuid.UUID, input UpdatePermissionsDto) error
	// GetRoles returns every role, sorted by name.
	GetRoles(ctx context.Context) (ddd.ListResultDto[RoleLookupDto], error)
	// GetUsers returns one page of the users.
	GetUsers(ctx context.Context, input GetUserLookupListInput) (ddd.PagedResultDto[UserLookupDto], error)
}

// PermissionIntegrationService answers other modules. It works for the application: it
// checks no permission and has no route.
type PermissionIntegrationService interface {
	// GetGrantedNames returns the names of the permissions that a user effectively
	// has, from their own grants and those of their roles, in the order of the
	// definitions. There are none for an unknown user, and the result is never nil.
	GetGrantedNames(ctx context.Context, userID uuid.UUID) ([]string, error)
}

// GetPermissionListResultDto is what a role or a user is granted, among all the
// permissions.
type GetPermissionListResultDto struct {
	EntityDisplayName string               `json:"entityDisplayName" doc:"Name of the role or of the user"`
	Groups            []PermissionGroupDto `json:"groups" nullable:"false" doc:"One for each module that defines permissions"`
}

// PermissionGroupDto is the permissions of a module.
type PermissionGroupDto struct {
	Name        string                   `json:"name"`
	Permissions []PermissionGrantInfoDto `json:"permissions" nullable:"false" doc:"Each one followed by its children"`
}

// PermissionGrantInfoDto is a permission, and whether the role or the user has it.
type PermissionGrantInfoDto struct {
	Name           string   `json:"name"`
	ParentName     string   `json:"parentName" doc:"Empty at the top of the group"`
	IsGranted      bool     `json:"isGranted" doc:"Whether it is granted to this very role or user"`
	GrantedByRoles []string `json:"grantedByRoles" nullable:"false" doc:"Names of the roles from which the user has it too"`
	IsEditable     bool     `json:"isEditable" doc:"Whether the current user may grant and revoke it"`
}

// UpdatePermissionsDto gives the permissions that a role or a user is granted from
// now on.
type UpdatePermissionsDto struct {
	GrantedNames []string `json:"grantedNames" nullable:"false" maxItems:"1000" doc:"Every permission granted, those already granted included"`
	// PreviousGrantedNames are the grants from which the caller made the change.
	PreviousGrantedNames []string `json:"previousGrantedNames" nullable:"false" maxItems:"1000" doc:"The permissions granted when the caller read them: when they have changed since, nothing is saved"`
}

// RoleLookupDto is a role to choose.
type RoleLookupDto struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// UserLookupDto is a user to choose.
type UserLookupDto struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email" doc:"Empty when the account has none"`
}

// GetUserLookupListInput asks for one page of the users, sorted by name by default.
// They can also be sorted by email and createdAt.
type GetUserLookupListInput struct {
	ddd.PagedAndSortedResultRequestDto
	Filter string `query:"filter" maxLength:"256" doc:"Text that the name or the email contains, whatever its case"`
}
