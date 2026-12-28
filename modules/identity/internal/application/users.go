package application

import (
	"context"
	"time"
	"uuid"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/modules/identity/contracts"
	"github.com/cairn-go/cairn/modules/identity/internal/domain"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/uow"
)

// UserAppService implements the contract of the same name.
type UserAppService struct {
	users   domain.UserRepository
	roles   domain.RoleRepository
	checker authorization.Checker
	uow     *uow.Runner
	now     func() time.Time
}

var _ contracts.UserAppService = (*UserAppService)(nil)

// NewUserAppService returns the service.
func NewUserAppService(users domain.UserRepository, roles domain.RoleRepository, checker authorization.Checker, runner *uow.Runner, now func() time.Time) *UserAppService {
	return &UserAppService{users: users, roles: roles, checker: checker, uow: runner, now: now}
}

// GetList returns one page of the users.
func (s *UserAppService) GetList(ctx context.Context, input contracts.GetUserListInput) (ddd.PagedResultDto[contracts.UserDto], error) {
	if err := authorization.Require(ctx, s.checker, contracts.PermissionUsers); err != nil {
		return ddd.PagedResultDto[contracts.UserDto]{}, err
	}
	return userPage(ctx, s.users, s.roles, input)
}

// GetAssignableRoles returns the roles that the current user may give.
func (s *UserAppService) GetAssignableRoles(ctx context.Context) (ddd.ListResultDto[contracts.RoleDto], error) {
	current, err := s.requireRoleManager(ctx)
	if err != nil {
		return ddd.ListResultDto[contracts.RoleDto]{}, err
	}
	manager, err := s.users.Get(ctx, current.ID)
	if err != nil {
		return ddd.ListResultDto[contracts.RoleDto]{}, err
	}
	admin, err := adminRole(ctx, s.roles)
	if err != nil {
		return ddd.ListResultDto[contracts.RoleDto]{}, err
	}
	roles, err := s.roles.GetList(ctx)
	if err != nil {
		return ddd.ListResultDto[contracts.RoleDto]{}, err
	}
	var assignable []*domain.Role
	for _, role := range roles {
		if manager.MayAssign(role.ID(), admin.ID()) {
			assignable = append(assignable, role)
		}
	}
	return ddd.NewListResultDto(toRoleDtos(assignable)), nil
}

// UpdateRoles replaces the roles of a user.
func (s *UserAppService) UpdateRoles(ctx context.Context, id uuid.UUID, input contracts.UpdateUserRolesDto) (contracts.UserDto, error) {
	current, err := s.requireRoleManager(ctx)
	if err != nil {
		return contracts.UserDto{}, err
	}
	var updated contracts.UserDto
	err = s.uow.Do(ctx, func(ctx context.Context) error {
		user, err := s.users.Lock(ctx, id)
		if err != nil {
			return err
		}
		if err := user.ConfirmRoles(input.PreviousRoleIDs); err != nil {
			return err
		}
		manager, err := s.users.Get(ctx, current.ID)
		if err != nil {
			return err
		}
		admin, err := adminRole(ctx, s.roles)
		if err != nil {
			return err
		}
		if err := s.roles.LockMany(ctx, input.RoleIDs); err != nil {
			return err
		}
		if err := user.ChangeRoles(input.RoleIDs, manager, admin.ID()); err != nil {
			return err
		}
		user.MarkUpdated(s.now(), current.ID)
		if err := s.users.Update(ctx, user); err != nil {
			return err
		}
		roles, err := s.roles.GetList(ctx)
		updated = toUserDto(user, roles)
		return err
	})
	return updated, err
}

func (s *UserAppService) requireRoleManager(ctx context.Context) (security.User, error) {
	user, err := security.RequireUser(ctx)
	if err != nil {
		return security.User{}, err
	}
	return user, authorization.Require(ctx, s.checker, contracts.PermissionUsersManageRoles)
}

// UserIntegrationService implements the contract of the same name.
type UserIntegrationService struct {
	users domain.UserRepository
	roles domain.RoleRepository
	uow   *uow.Runner
	now   func() time.Time
}

var _ contracts.UserIntegrationService = (*UserIntegrationService)(nil)

// NewUserIntegrationService returns the service.
func NewUserIntegrationService(users domain.UserRepository, roles domain.RoleRepository, runner *uow.Runner, now func() time.Time) *UserIntegrationService {
	return &UserIntegrationService{users: users, roles: roles, uow: runner, now: now}
}

// CreateOrUpdate makes a user follow their account. It is open to every caller in
// the process: at a sign-in there is no current user yet.
func (s *UserIntegrationService) CreateOrUpdate(ctx context.Context, input contracts.CreateOrUpdateUserDto) (contracts.CreateOrUpdateUserResultDto, error) {
	var result contracts.CreateOrUpdateUserResultDto
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		user, found, err := s.users.LockSubject(ctx, input.Subject)
		if err != nil {
			return err
		}
		if !found {
			if user, err = domain.NewUser(uuid.NewV7(), input.Subject, input.Name, input.Email); err != nil {
				return err
			}
			result = contracts.CreateOrUpdateUserResultDto{ID: user.ID(), Created: true}
			user.MarkCreated(s.now(), uuid.Nil())
			return s.users.Insert(ctx, user)
		}
		result = contracts.CreateOrUpdateUserResultDto{ID: user.ID()}
		changed, err := user.UpdateProfile(input.Name, input.Email)
		if err != nil || !changed {
			return err
		}
		user.MarkUpdated(s.now(), uuid.Nil())
		return s.users.Update(ctx, user)
	})
	if err != nil {
		return contracts.CreateOrUpdateUserResultDto{}, err
	}
	return result, nil
}

// AssignAdminRole gives a user the role admin. It is open to every caller in the
// process, for the first administrator.
func (s *UserIntegrationService) AssignAdminRole(ctx context.Context, id uuid.UUID) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		user, err := s.users.Lock(ctx, id)
		if err != nil {
			return err
		}
		admin, err := adminRole(ctx, s.roles)
		if err != nil {
			return err
		}
		user.AppointAdministrator(admin.ID())
		user.MarkUpdated(s.now(), uuid.Nil())
		return s.users.Update(ctx, user)
	})
}

// Get returns a user with their roles. It is open to every caller in the process.
func (s *UserIntegrationService) Get(ctx context.Context, id uuid.UUID) (contracts.UserDto, error) {
	user, err := s.users.Get(ctx, id)
	if err != nil {
		return contracts.UserDto{}, err
	}
	roles, err := s.roles.GetList(ctx)
	if err != nil {
		return contracts.UserDto{}, err
	}
	return toUserDto(user, roles), nil
}

// GetList returns one page of the users. It is open to every caller in the process.
func (s *UserIntegrationService) GetList(ctx context.Context, input contracts.GetUserListInput) (ddd.PagedResultDto[contracts.UserDto], error) {
	return userPage(ctx, s.users, s.roles, input)
}

// GetLookup returns the names and the emails of users. It is open to every caller in
// the process.
func (s *UserIntegrationService) GetLookup(ctx context.Context, ids []uuid.UUID) ([]contracts.UserLookupDto, error) {
	found, err := s.users.GetLookup(ctx, ids)
	if err != nil {
		return nil, err
	}
	users := make([]contracts.UserLookupDto, 0, len(found))
	for _, user := range found {
		users = append(users, contracts.UserLookupDto(user))
	}
	return users, nil
}

// GetRoleIDs returns the ids of a user's roles. It is open to every caller in the
// process: permission-management asks for them at each check.
func (s *UserIntegrationService) GetRoleIDs(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	user, found, err := s.users.Find(ctx, id)
	if err != nil || !found {
		return nil, err
	}
	return user.RoleIDs(), nil
}

// userPage reads one page of the users, with their roles.
func userPage(ctx context.Context, users domain.UserRepository, roles domain.RoleRepository, input contracts.GetUserListInput) (ddd.PagedResultDto[contracts.UserDto], error) {
	page, total, err := users.GetList(ctx, input.Filter, input.Sorting, input.SkipCount, input.MaxResultCount)
	if err != nil {
		return ddd.PagedResultDto[contracts.UserDto]{}, err
	}
	allRoles, err := roles.GetList(ctx)
	if err != nil {
		return ddd.PagedResultDto[contracts.UserDto]{}, err
	}
	items := make([]contracts.UserDto, 0, len(page))
	for _, user := range page {
		items = append(items, toUserDto(user, allRoles))
	}
	return ddd.NewPagedResultDto(total, items), nil
}

// toUserDto takes the names of the user's roles from roles, whose order it keeps.
func toUserDto(user *domain.User, roles []*domain.Role) contracts.UserDto {
	held := make([]contracts.RoleDto, 0, len(user.RoleIDs()))
	for _, role := range roles {
		if user.HasRole(role.ID()) {
			held = append(held, toRoleDto(role))
		}
	}
	return contracts.UserDto{ID: user.ID(), Name: user.Name(), Email: user.Email(), Roles: held}
}
