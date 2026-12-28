// Package application holds the use cases of identity.
package application

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/modules/identity/contracts"
	"github.com/cairn-go/cairn/modules/identity/internal/domain"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/uow"
)

// RoleAppService implements the contract of the same name.
type RoleAppService struct {
	roles   domain.RoleRepository
	users   domain.UserRepository
	checker authorization.Checker
	uow     *uow.Runner
	now     func() time.Time
}

var _ contracts.RoleAppService = (*RoleAppService)(nil)

// NewRoleAppService returns the service.
func NewRoleAppService(roles domain.RoleRepository, users domain.UserRepository, checker authorization.Checker, runner *uow.Runner, now func() time.Time) *RoleAppService {
	return &RoleAppService{roles: roles, users: users, checker: checker, uow: runner, now: now}
}

// GetList returns every role.
func (s *RoleAppService) GetList(ctx context.Context) (ddd.ListResultDto[contracts.RoleDto], error) {
	if err := authorization.Require(ctx, s.checker, contracts.PermissionRoles); err != nil {
		return ddd.ListResultDto[contracts.RoleDto]{}, err
	}
	roles, err := s.roles.GetList(ctx)
	if err != nil {
		return ddd.ListResultDto[contracts.RoleDto]{}, err
	}
	return ddd.NewListResultDto(toRoleDtos(roles)), nil
}

// Create adds a role.
func (s *RoleAppService) Create(ctx context.Context, input contracts.CreateRoleDto) (contracts.RoleDto, error) {
	user, err := s.requireUser(ctx, contracts.PermissionRolesCreate)
	if err != nil {
		return contracts.RoleDto{}, err
	}
	role, err := domain.NewRole(uuid.NewV7(), input.Name)
	if err != nil {
		return contracts.RoleDto{}, err
	}
	role.MarkCreated(s.now(), user.ID)
	if err := s.uow.Do(ctx, func(ctx context.Context) error { return s.roles.Insert(ctx, role) }); err != nil {
		return contracts.RoleDto{}, err
	}
	return toRoleDto(role), nil
}

// Update renames a role.
func (s *RoleAppService) Update(ctx context.Context, id uuid.UUID, input contracts.UpdateRoleDto) (contracts.RoleDto, error) {
	user, err := s.requireUser(ctx, contracts.PermissionRolesUpdate)
	if err != nil {
		return contracts.RoleDto{}, err
	}
	var role *domain.Role
	err = s.uow.Do(ctx, func(ctx context.Context) error {
		var err error
		if role, err = s.roles.Get(ctx, id); err != nil {
			return err
		}
		if err := role.Rename(input.Name); err != nil {
			return err
		}
		role.MarkUpdated(s.now(), user.ID)
		return s.roles.Update(ctx, role)
	})
	if err != nil {
		return contracts.RoleDto{}, err
	}
	return toRoleDto(role), nil
}

// Delete deletes a role and takes it from its users.
func (s *RoleAppService) Delete(ctx context.Context, id uuid.UUID) error {
	if err := authorization.Require(ctx, s.checker, contracts.PermissionRolesDelete); err != nil {
		return err
	}
	return s.uow.Do(ctx, func(ctx context.Context) error {
		role, found, err := s.roles.Find(ctx, id)
		if err != nil || !found {
			return err
		}
		if err := role.Delete(); err != nil {
			return err
		}
		// The role first: whoever is assigning it then finds that it is gone, or
		// has already done it and is seen by the second statement.
		if err := s.roles.Delete(ctx, role); err != nil {
			return err
		}
		return s.users.RemoveRole(ctx, role.ID())
	})
}

func (s *RoleAppService) requireUser(ctx context.Context, permission string) (security.User, error) {
	user, err := security.RequireUser(ctx)
	if err != nil {
		return security.User{}, err
	}
	return user, authorization.Require(ctx, s.checker, permission)
}

// RoleIntegrationService implements the contract of the same name.
type RoleIntegrationService struct {
	roles domain.RoleRepository
}

var _ contracts.RoleIntegrationService = (*RoleIntegrationService)(nil)

// NewRoleIntegrationService returns the service.
func NewRoleIntegrationService(roles domain.RoleRepository) *RoleIntegrationService {
	return &RoleIntegrationService{roles: roles}
}

// GetAdminRole returns the role admin. It is open to every caller in the process.
func (s *RoleIntegrationService) GetAdminRole(ctx context.Context) (contracts.RoleDto, error) {
	role, err := adminRole(ctx, s.roles)
	if err != nil {
		return contracts.RoleDto{}, err
	}
	return toRoleDto(role), nil
}

// Get returns a role. It is open to every caller in the process.
func (s *RoleIntegrationService) Get(ctx context.Context, id uuid.UUID) (contracts.RoleDto, error) {
	role, err := s.roles.Get(ctx, id)
	if err != nil {
		return contracts.RoleDto{}, err
	}
	return toRoleDto(role), nil
}

// GetList returns every role. It is open to every caller in the process.
func (s *RoleIntegrationService) GetList(ctx context.Context) (ddd.ListResultDto[contracts.RoleDto], error) {
	roles, err := s.roles.GetList(ctx)
	if err != nil {
		return ddd.ListResultDto[contracts.RoleDto]{}, err
	}
	return ddd.NewListResultDto(toRoleDtos(roles)), nil
}

// Lock keeps a role as it is. It is open to every caller in the process.
func (s *RoleIntegrationService) Lock(ctx context.Context, id uuid.UUID) error {
	return s.roles.LockMany(ctx, []uuid.UUID{id})
}

// adminRole returns the role admin, that the seeder has created.
func adminRole(ctx context.Context, roles domain.RoleRepository) (*domain.Role, error) {
	role, found, err := roles.FindAdmin(ctx)
	if err == nil && !found {
		err = errors.New("identity: the role admin is missing: run the seeders")
	}
	return role, err
}

// RoleSeeder creates the role admin.
type RoleSeeder struct {
	roles domain.RoleRepository
	now   func() time.Time
}

// NewRoleSeeder returns the seeder.
func NewRoleSeeder(roles domain.RoleRepository, now func() time.Time) *RoleSeeder {
	return &RoleSeeder{roles: roles, now: now}
}

// Seed adds the role unless it exists, in the unit of work of the host.
func (s *RoleSeeder) Seed(ctx context.Context) error {
	_, found, err := s.roles.FindAdmin(ctx)
	if err != nil || found {
		return err
	}
	role := domain.NewAdminRole(uuid.NewV7())
	role.MarkCreated(s.now(), uuid.Nil())
	return s.roles.Insert(ctx, role)
}

func toRoleDtos(roles []*domain.Role) []contracts.RoleDto {
	dtos := make([]contracts.RoleDto, 0, len(roles))
	for _, role := range roles {
		dtos = append(dtos, toRoleDto(role))
	}
	return dtos
}

func toRoleDto(role *domain.Role) contracts.RoleDto {
	return contracts.RoleDto{ID: role.ID(), Name: role.Name(), IsStatic: role.IsStatic()}
}
