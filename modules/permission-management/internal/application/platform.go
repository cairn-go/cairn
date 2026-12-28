package application

import (
	"context"

	"github.com/cairn-go/cairn/authorization"
	identity "github.com/cairn-go/cairn/modules/identity/contracts"
	identityshared "github.com/cairn-go/cairn/modules/identity/shared"
	"github.com/cairn-go/cairn/modules/permission-management/internal/domain"
)

// AdminSeeder grants every permission to the role admin.
type AdminSeeder struct {
	grants      domain.GrantsRepository
	roles       identity.RoleIntegrationService
	definitions *authorization.Registry
}

// NewAdminSeeder returns the seeder. The definitions of every module must be there
// when it runs.
func NewAdminSeeder(grants domain.GrantsRepository, roles identity.RoleIntegrationService, definitions *authorization.Registry) *AdminSeeder {
	return &AdminSeeder{grants: grants, roles: roles, definitions: definitions}
}

// Seed adds the permissions that the role lacks, in the unit of work of the host.
func (s *AdminSeeder) Seed(ctx context.Context) error {
	admin, err := s.roles.GetAdminRole(ctx)
	if err != nil {
		return err
	}
	grants, err := s.grants.Lock(ctx, domain.Role(admin.ID))
	if err != nil {
		return err
	}
	if err := grants.GrantAll(definedNames(s.definitions)); err != nil {
		return err
	}
	return s.grants.Update(ctx, grants)
}

// RoleDeletedHandler deletes the grants of a deleted role.
type RoleDeletedHandler struct {
	grants domain.GrantsRepository
}

// NewRoleDeletedHandler returns the handler.
func NewRoleDeletedHandler(grants domain.GrantsRepository) *RoleDeletedHandler {
	return &RoleDeletedHandler{grants: grants}
}

// Handle runs in the transaction that deletes the role. That one has the row of the
// role, and whoever changes the grants locks it first: no grant can come later.
func (h *RoleDeletedHandler) Handle(ctx context.Context, event identityshared.RoleDeleted) error {
	return h.grants.Delete(ctx, domain.Role(event.ID))
}
