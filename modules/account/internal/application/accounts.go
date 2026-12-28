// Package application holds the use cases of account.
package application

import (
	"context"

	"github.com/cairn-go/cairn/modules/account/contracts"
	"github.com/cairn-go/cairn/modules/account/internal/domain"
	identity "github.com/cairn-go/cairn/modules/identity/contracts"
	permissions "github.com/cairn-go/cairn/modules/permission-management/contracts"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/uow"
)

// AccountAppService implements the contract of the same name.
type AccountAppService struct {
	users              identity.UserIntegrationService
	uow                *uow.Runner
	firstAdministrator domain.FirstAdministrator
}

var _ contracts.AccountAppService = (*AccountAppService)(nil)

// NewAccountAppService returns the service. An empty firstAdminEmail appoints nobody.
func NewAccountAppService(users identity.UserIntegrationService, runner *uow.Runner, firstAdminEmail string) (*AccountAppService, error) {
	firstAdministrator, err := domain.NewFirstAdministrator(firstAdminEmail)
	if err != nil {
		return nil, err
	}
	return &AccountAppService{users: users, uow: runner, firstAdministrator: firstAdministrator}, nil
}

// SignIn creates or updates the user of an account. It is open to anonymous callers.
func (s *AccountAppService) SignIn(ctx context.Context, input contracts.SignInDto) (contracts.SignedInUserDto, error) {
	account, err := domain.NewAccount(input.Subject, input.Name, input.UserName, input.Email, input.EmailVerified)
	if err != nil {
		return contracts.SignedInUserDto{}, err
	}
	user := contracts.SignedInUserDto{Name: account.Name(), Email: account.Email()}
	// One unit of work: a user created without the role would not be created again,
	// so nobody would give it to them. Of two simultaneous first sign-ins, identity
	// makes the second wait for the end of this one, and only one creates the user.
	err = s.uow.Do(ctx, func(ctx context.Context) error {
		result, err := s.users.CreateOrUpdate(ctx, identity.CreateOrUpdateUserDto{
			Subject: account.Subject(), Name: account.Name(), Email: account.Email(),
		})
		if err != nil {
			return err
		}
		user.ID = result.ID
		if result.Created && s.firstAdministrator.Is(account) {
			return s.users.AssignAdminRole(ctx, result.ID)
		}
		return nil
	})
	if err != nil {
		return contracts.SignedInUserDto{}, err
	}
	return user, nil
}

// CurrentUserAppService implements the contract of the same name.
type CurrentUserAppService struct {
	permissions permissions.PermissionIntegrationService
}

var _ contracts.CurrentUserAppService = (*CurrentUserAppService)(nil)

// NewCurrentUserAppService returns the service.
func NewCurrentUserAppService(granted permissions.PermissionIntegrationService) *CurrentUserAppService {
	return &CurrentUserAppService{permissions: granted}
}

// Get returns the current user. Any signed-in user may ask who they are.
func (s *CurrentUserAppService) Get(ctx context.Context) (contracts.CurrentUserDto, error) {
	user, err := security.RequireUser(ctx)
	if err != nil {
		return contracts.CurrentUserDto{}, err
	}
	names, err := s.permissions.GetGrantedNames(ctx, user.ID)
	if err != nil {
		return contracts.CurrentUserDto{}, err
	}
	return contracts.CurrentUserDto{ID: user.ID, Name: user.Name, Email: user.Email, Permissions: names}, nil
}
