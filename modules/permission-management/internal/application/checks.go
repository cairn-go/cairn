package application

import (
	"context"
	"slices"
	"uuid"

	"github.com/cairn-go/cairn/authorization"
	identity "github.com/cairn-go/cairn/modules/identity/contracts"
	"github.com/cairn-go/cairn/modules/permission-management/contracts"
	"github.com/cairn-go/cairn/modules/permission-management/internal/domain"
	"github.com/cairn-go/cairn/security"
)

// effectivePermissions finds what a user may do: their grants and those of their
// roles, combined.
type effectivePermissions struct {
	grants      domain.GrantsRepository
	users       identity.UserIntegrationService
	definitions *authorization.Registry
}

// of returns a function that tells whether the user effectively has a permission.
// It reads the grants once.
func (p *effectivePermissions) of(ctx context.Context, userID uuid.UUID) (func(name string) bool, error) {
	roleIDs, err := p.users.GetRoleIDs(ctx, userID)
	if err != nil {
		return nil, err
	}
	holders := []domain.Holder{domain.User(userID)}
	for _, id := range roleIDs {
		holders = append(holders, domain.Role(id))
	}
	all, err := p.grants.GetMany(ctx, holders)
	if err != nil {
		return nil, err
	}
	granted := func(name string) bool {
		return slices.ContainsFunc(all, func(grants *domain.Grants) bool { return grants.Has(name) })
	}
	return func(name string) bool { return p.definitions.IsEffective(name, granted) }, nil
}

// Checker answers the permission checks of every module.
type Checker struct {
	permissions effectivePermissions
}

var _ authorization.Checker = (*Checker)(nil)

// NewChecker returns the checker.
func NewChecker(grants domain.GrantsRepository, users identity.UserIntegrationService, definitions *authorization.Registry) *Checker {
	return &Checker{permissions: effectivePermissions{grants: grants, users: users, definitions: definitions}}
}

// IsGranted implements [authorization.Checker].
func (c *Checker) IsGranted(ctx context.Context, name string) (bool, error) {
	user, signedIn := security.CurrentUser(ctx)
	if !signedIn {
		return false, nil
	}
	holds, err := c.permissions.of(ctx, user.ID)
	if err != nil {
		return false, err
	}
	return holds(name), nil
}

// PermissionIntegrationService implements the contract of the same name.
type PermissionIntegrationService struct {
	permissions effectivePermissions
}

var _ contracts.PermissionIntegrationService = (*PermissionIntegrationService)(nil)

// NewPermissionIntegrationService returns the service.
func NewPermissionIntegrationService(grants domain.GrantsRepository, users identity.UserIntegrationService, definitions *authorization.Registry) *PermissionIntegrationService {
	return &PermissionIntegrationService{permissions: effectivePermissions{grants: grants, users: users, definitions: definitions}}
}

// GetGrantedNames returns the names of what a user may do. It is open to every
// caller in the process: account gives them to the front end.
func (s *PermissionIntegrationService) GetGrantedNames(ctx context.Context, userID uuid.UUID) ([]string, error) {
	holds, err := s.permissions.of(ctx, userID)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, name := range definedNames(s.permissions.definitions) {
		if holds(name) {
			names = append(names, name)
		}
	}
	return names, nil
}

// definedNames returns the permissions of every module, each one followed by its
// descendants.
func definedNames(definitions *authorization.Registry) []string {
	var names []string
	for _, group := range definitions.Groups() {
		for _, permission := range group.Permissions {
			names = append(append(names, permission.Name), definitions.Descendants(permission.Name)...)
		}
	}
	return names
}
