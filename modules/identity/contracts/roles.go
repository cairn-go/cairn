package contracts

import (
	"context"
	"uuid"

	"github.com/cairn-go/cairn/ddd"
)

// RoleAppService manages the roles. Each method requires the permission it names.
type RoleAppService interface {
	// GetList returns every role, sorted by name (PermissionRoles).
	GetList(ctx context.Context) (ddd.ListResultDto[RoleDto], error)
	// Create adds a role (PermissionRolesCreate). Names that differ only by case
	// are the same.
	Create(ctx context.Context, input CreateRoleDto) (RoleDto, error)
	// Update renames a role, unless it is static (PermissionRolesUpdate).
	Update(ctx context.Context, id uuid.UUID, input UpdateRoleDto) (RoleDto, error)
	// Delete deletes a role and takes it from its users, unless it is static
	// (PermissionRolesDelete). It succeeds when there is no such role.
	Delete(ctx context.Context, id uuid.UUID) error
}

// RoleIntegrationService answers other modules. It works for the application: it
// checks no permission and has no route.
type RoleIntegrationService interface {
	// GetAdminRole returns the static role admin, which the module seeds.
	GetAdminRole(ctx context.Context) (RoleDto, error)
	// Get returns a role.
	Get(ctx context.Context, id uuid.UUID) (RoleDto, error)
	// GetList returns every role, sorted by name.
	GetList(ctx context.Context) (ddd.ListResultDto[RoleDto], error)
	// Lock keeps a role from being renamed or deleted until the unit of work of ctx
	// ends, so that what another module saves about the role does not outlive it.
	// It fails with a not found error when there is no such role, and outside of a
	// unit of work.
	Lock(ctx context.Context, id uuid.UUID) error
}

// RoleDto is a role as its readers see it.
type RoleDto struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// IsStatic is true for a role that can be neither renamed nor deleted.
	IsStatic bool `json:"isStatic" doc:"Whether the role can be neither renamed nor deleted"`
}

// CreateRoleDto describes a new role.
type CreateRoleDto struct {
	Name string `json:"name" minLength:"1" maxLength:"256" doc:"Unique name of the role, whatever its case"`
}

// UpdateRoleDto changes a role.
type UpdateRoleDto struct {
	Name string `json:"name" minLength:"1" maxLength:"256" doc:"Unique name of the role, whatever its case"`
}
