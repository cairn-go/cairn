// Package application holds the use cases of permission-management.
package application

import (
	"context"
	"slices"
	"uuid"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/ddd"
	identity "github.com/cairn-go/cairn/modules/identity/contracts"
	"github.com/cairn-go/cairn/modules/permission-management/contracts"
	"github.com/cairn-go/cairn/modules/permission-management/internal/domain"
	"github.com/cairn-go/cairn/modules/permission-management/shared"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/uow"
)

// PermissionAppService implements the contract of the same name.
type PermissionAppService struct {
	grants      domain.GrantsRepository
	users       identity.UserIntegrationService
	roles       identity.RoleIntegrationService
	definitions *authorization.Registry
	checker     authorization.Checker
	uow         *uow.Runner
}

var _ contracts.PermissionAppService = (*PermissionAppService)(nil)

// NewPermissionAppService returns the service.
func NewPermissionAppService(grants domain.GrantsRepository, users identity.UserIntegrationService, roles identity.RoleIntegrationService, definitions *authorization.Registry, checker authorization.Checker, runner *uow.Runner) *PermissionAppService {
	return &PermissionAppService{grants: grants, users: users, roles: roles, definitions: definitions, checker: checker, uow: runner}
}

// Get returns the permissions of a role or a user.
func (s *PermissionAppService) Get(ctx context.Context, providerName string, providerKey uuid.UUID) (contracts.GetPermissionListResultDto, error) {
	current, err := s.requireGranter(ctx)
	if err != nil {
		return contracts.GetPermissionListResultDto{}, err
	}
	holder, err := domain.NewHolder(providerName, providerKey)
	if err != nil {
		return contracts.GetPermissionListResultDto{}, err
	}
	displayName, roles, err := s.describe(ctx, holder)
	if err != nil {
		return contracts.GetPermissionListResultDto{}, err
	}
	holders := []domain.Holder{holder}
	for _, role := range roles {
		holders = append(holders, domain.Role(role.ID))
	}
	all, err := s.grants.GetMany(ctx, holders)
	if err != nil {
		return contracts.GetPermissionListResultDto{}, err
	}
	granter, err := s.granter(ctx, current.ID)
	if err != nil {
		return contracts.GetPermissionListResultDto{}, err
	}

	toDto := func(name, parent string) contracts.PermissionGrantInfoDto {
		dto := contracts.PermissionGrantInfoDto{
			Name: name, ParentName: parent, IsGranted: all[0].Has(name), GrantedByRoles: []string{}, IsEditable: granter.MayGrant(name),
		}
		for i, role := range roles {
			if all[i+1].Has(name) {
				dto.GrantedByRoles = append(dto.GrantedByRoles, role.Name)
			}
		}
		return dto
	}
	return contracts.GetPermissionListResultDto{
		EntityDisplayName: displayName, Groups: toPermissionGroupDtos(s.definitions.Groups(), toDto),
	}, nil
}

// Update replaces the grants of a role or a user.
func (s *PermissionAppService) Update(ctx context.Context, providerName string, providerKey uuid.UUID, input contracts.UpdatePermissionsDto) error {
	current, err := s.requireGranter(ctx)
	if err != nil {
		return err
	}
	holder, err := domain.NewHolder(providerName, providerKey)
	if err != nil {
		return err
	}
	return s.uow.Do(ctx, func(ctx context.Context) error {
		if err := s.lockHolder(ctx, holder); err != nil {
			return err
		}
		grants, err := s.grants.Lock(ctx, holder)
		if err != nil {
			return err
		}
		if err := grants.Confirm(input.PreviousGrantedNames, s.definitions); err != nil {
			return err
		}
		granter, err := s.granter(ctx, current.ID)
		if err != nil {
			return err
		}
		if err := grants.Change(input.GrantedNames, granter, s.definitions); err != nil {
			return err
		}
		return s.grants.Update(ctx, grants)
	})
}

// GetRoles returns every role.
func (s *PermissionAppService) GetRoles(ctx context.Context) (ddd.ListResultDto[contracts.RoleLookupDto], error) {
	if err := authorization.Require(ctx, s.checker, contracts.PermissionGrant); err != nil {
		return ddd.ListResultDto[contracts.RoleLookupDto]{}, err
	}
	roles, err := s.roles.GetList(ctx)
	if err != nil {
		return ddd.ListResultDto[contracts.RoleLookupDto]{}, err
	}
	items := make([]contracts.RoleLookupDto, 0, len(roles.Items))
	for _, role := range roles.Items {
		items = append(items, contracts.RoleLookupDto{ID: role.ID, Name: role.Name})
	}
	return ddd.NewListResultDto(items), nil
}

// GetUsers returns one page of the users.
func (s *PermissionAppService) GetUsers(ctx context.Context, input contracts.GetUserLookupListInput) (ddd.PagedResultDto[contracts.UserLookupDto], error) {
	if err := authorization.Require(ctx, s.checker, contracts.PermissionGrant); err != nil {
		return ddd.PagedResultDto[contracts.UserLookupDto]{}, err
	}
	users, err := s.users.GetList(ctx, identity.GetUserListInput{
		PagedAndSortedResultRequestDto: input.PagedAndSortedResultRequestDto, Filter: input.Filter,
	})
	if err != nil {
		return ddd.PagedResultDto[contracts.UserLookupDto]{}, err
	}
	items := make([]contracts.UserLookupDto, 0, len(users.Items))
	for i := range users.Items {
		user := &users.Items[i]
		items = append(items, contracts.UserLookupDto{ID: user.ID, Name: user.Name, Email: user.Email})
	}
	return ddd.NewPagedResultDto(users.TotalCount, items), nil
}

func (s *PermissionAppService) requireGranter(ctx context.Context) (security.User, error) {
	user, err := security.RequireUser(ctx)
	if err != nil {
		return security.User{}, err
	}
	return user, authorization.Require(ctx, s.checker, contracts.PermissionGrant)
}

// granter tells what the current user may grant.
func (s *PermissionAppService) granter(ctx context.Context, userID uuid.UUID) (domain.Granter, error) {
	admin, err := s.roles.GetAdminRole(ctx)
	if err != nil {
		return domain.Granter{}, err
	}
	roleIDs, err := s.users.GetRoleIDs(ctx, userID)
	if err != nil {
		return domain.Granter{}, err
	}
	permissions := effectivePermissions{grants: s.grants, users: s.users, definitions: s.definitions}
	holds, err := permissions.of(ctx, userID)
	if err != nil {
		return domain.Granter{}, err
	}
	return domain.Granter{IsAdministrator: slices.Contains(roleIDs, admin.ID), Holds: holds}, nil
}

// describe returns the name of a role or of a user, and the roles of the user. It
// fails with identity's not found error when there is no such one.
func (s *PermissionAppService) describe(ctx context.Context, holder domain.Holder) (displayName string, roles []identity.RoleDto, err error) {
	if holder.ProviderName() == shared.ProviderRole {
		role, err := s.roles.Get(ctx, holder.ProviderKey())
		return role.Name, nil, err
	}
	user, err := s.users.Get(ctx, holder.ProviderKey())
	return user.Name, user.Roles, err
}

// lockHolder makes sure that the role or the user exists. A role then stays until
// the unit of work ends, so that no grant outlives it; a user is never deleted.
func (s *PermissionAppService) lockHolder(ctx context.Context, holder domain.Holder) error {
	if holder.ProviderName() == shared.ProviderRole {
		return s.roles.Lock(ctx, holder.ProviderKey())
	}
	_, err := s.users.Get(ctx, holder.ProviderKey())
	return err
}

// toPermissionGroupDtos lists the permissions of each group, each one followed by
// its children.
func toPermissionGroupDtos(groups []authorization.PermissionGroup, toDto func(name, parent string) contracts.PermissionGrantInfoDto) []contracts.PermissionGroupDto {
	dtos := make([]contracts.PermissionGroupDto, 0, len(groups))
	for _, group := range groups {
		permissions := []contracts.PermissionGrantInfoDto{}
		var add func(children []authorization.Permission, parent string)
		add = func(children []authorization.Permission, parent string) {
			for _, permission := range children {
				permissions = append(permissions, toDto(permission.Name, parent))
				add(permission.Children, permission.Name)
			}
		}
		add(group.Permissions, "")
		dtos = append(dtos, contracts.PermissionGroupDto{Name: group.Name, Permissions: permissions})
	}
	return dtos
}
