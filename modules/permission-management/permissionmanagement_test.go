package permissionmanagement_test

import (
	"database/sql"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/modules/identity"
	identitycontracts "github.com/cairn-go/cairn/modules/identity/contracts"
	permissionmanagement "github.com/cairn-go/cairn/modules/permission-management"
	"github.com/cairn-go/cairn/modules/permission-management/contracts"
	"github.com/cairn-go/cairn/modules/permission-management/shared"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/testkit"
)

const (
	permissionsPath = "/api/permission-management/permissions"
	rolesPath       = "/api/permission-management/roles"
	usersPath       = "/api/permission-management/users"
	// identityRolesPath is an operation of another module, which needs Identity.Roles.
	identityRolesPath = "/api/identity/roles"
)

var postgres testkit.Postgres

func TestMain(m *testing.M) { os.Exit(postgres.Run(m)) }

type descriptor module.Descriptor

func (d descriptor) Descriptor() module.Descriptor { return module.Descriptor(d) }

// library is a module that the host lists last, with permissions three levels deep.
var library = descriptor{Name: "library", Permissions: []authorization.PermissionGroup{{
	Name: "Library",
	Permissions: []authorization.Permission{
		{Name: "Library.Books", Children: []authorization.Permission{
			{Name: "Library.Books.Update", Children: []authorization.Permission{{Name: "Library.Books.Update.Price"}}},
			{Name: "Library.Books.Delete"},
		}},
		{Name: "Library.Authors"},
	},
}}}

// everyPermission is what the modules of the host define, in order.
var everyPermission = []string{
	"Identity.Users", "Identity.Users.ManageRoles",
	"Identity.Roles", "Identity.Roles.Create", "Identity.Roles.Update", "Identity.Roles.Delete",
	"PermissionManagement.Grant",
	"Library.Books", "Library.Books.Update", "Library.Books.Update.Price", "Library.Books.Delete", "Library.Authors",
}

// A host serves identity, permission-management, which answers every permission
// check, and library.
type host struct {
	*testkit.Host
	db          *sql.DB
	registry    *authorization.Registry
	identity    *identity.Module
	permissions *permissionmanagement.Module
	adminRole   uuid.UUID
}

func newHost(t *testing.T, others ...module.Module) *host {
	t.Helper()
	h := &host{}
	h.Host = testkit.NewHost(t, &postgres, func(services testkit.Services) (_ []module.Module, err error) {
		h.db, h.registry = services.DB, services.Permissions
		h.identity, err = identity.New(identity.Config{
			DB: services.DB, UnitOfWork: services.UnitOfWork, Checker: services.Checker, Now: time.Now,
		})
		if err != nil {
			return nil, err
		}
		h.permissions, err = permissionmanagement.New(permissionmanagement.Config{
			DB: services.DB, UnitOfWork: services.UnitOfWork, Permissions: services.Permissions,
			Users: h.identity.UserIntegration(), Roles: h.identity.RoleIntegration(),
		})
		return append([]module.Module{h.identity, h.permissions, library}, others...), err
	})
	h.Checker.Use(h.permissions.Checker())
	role, err := h.identity.RoleIntegration().GetAdminRole(t.Context())
	if err != nil {
		t.Fatalf("GetAdminRole: %v", err)
	}
	h.adminRole = role.ID
	return h
}

// signIn gives an account its local user, as the account module does.
func (h *host) signIn(t *testing.T, name string) security.User {
	t.Helper()
	account := identitycontracts.CreateOrUpdateUserDto{Subject: name, Name: name, Email: name + "@example.com"}
	result, err := h.identity.UserIntegration().CreateOrUpdate(t.Context(), account)
	if err != nil {
		t.Fatalf("CreateOrUpdate: %v", err)
	}
	return security.User{ID: result.ID, Name: account.Name, Email: account.Email}
}

// administrator signs a user in who has the role admin.
func (h *host) administrator(t *testing.T) *testkit.Client {
	t.Helper()
	user := h.signIn(t, "Administrator")
	if err := h.identity.UserIntegration().AssignAdminRole(t.Context(), user.ID); err != nil {
		t.Fatalf("AssignAdminRole: %v", err)
	}
	return h.As(user)
}

// grantedNames asks what the user may do, as the account module does.
func (h *host) grantedNames(t *testing.T, user security.User) []string {
	t.Helper()
	names, err := h.permissions.Integration().GetGrantedNames(t.Context(), user.ID)
	if err != nil {
		t.Fatalf("GetGrantedNames: %v", err)
	}
	return names
}

// isGranted asks the checker about one permission of the user.
func (h *host) isGranted(t *testing.T, user security.User, name string) bool {
	t.Helper()
	granted, err := h.permissions.Checker().IsGranted(security.WithUser(t.Context(), user), name)
	if err != nil {
		t.Fatalf("IsGranted: %v", err)
	}
	return granted
}

// storedGrants counts the rows about a role or a user: the API does not show those
// of a deleted role.
func (h *host) storedGrants(t *testing.T, providerKey uuid.UUID) (count int) {
	t.Helper()
	const query = "SELECT count(*) FROM permission_management_grants WHERE provider_key = $1"
	if err := h.db.QueryRowContext(t.Context(), query, providerKey.String()).Scan(&count); err != nil {
		t.Fatalf("count the grants: %v", err)
	}
	return count
}

func createRole(t *testing.T, client *testkit.Client, name string) uuid.UUID {
	t.Helper()
	var role identitycontracts.RoleDto
	client.Do(t, http.MethodPost, identityRolesPath, identitycontracts.CreateRoleDto{Name: name}).Want(t, http.StatusCreated, &role)
	return role.ID
}

// giveRoles gives roles to a user who has none.
func giveRoles(t *testing.T, client *testkit.Client, user security.User, roles ...uuid.UUID) {
	t.Helper()
	client.Do(t, http.MethodPut, "/api/identity/users/"+user.ID.String()+"/roles",
		identitycontracts.UpdateUserRolesDto{RoleIDs: roles, PreviousRoleIDs: []uuid.UUID{}}).Want(t, http.StatusOK, nil)
}

func grantsPath(providerName string, providerKey uuid.UUID) string {
	return permissionsPath + "?" + url.Values{"providerName": {providerName}, "providerKey": {providerKey.String()}}.Encode()
}

func roleGrants(role uuid.UUID) string { return grantsPath(shared.ProviderRole, role) }

func userGrants(user security.User) string { return grantsPath(shared.ProviderUser, user.ID) }

func getPermissions(t *testing.T, client *testkit.Client, path string) contracts.GetPermissionListResultDto {
	t.Helper()
	var list contracts.GetPermissionListResultDto
	client.Do(t, http.MethodGet, path, nil).Want(t, http.StatusOK, &list)
	return list
}

// namesWhere returns the names of the listed permissions that pass the test.
func namesWhere(list contracts.GetPermissionListResultDto, test func(contracts.PermissionGrantInfoDto) bool) []string {
	names := []string{}
	for _, group := range list.Groups {
		for i := range group.Permissions {
			if test(group.Permissions[i]) {
				names = append(names, group.Permissions[i].Name)
			}
		}
	}
	return names
}

func isGranted(permission contracts.PermissionGrantInfoDto) bool { return permission.IsGranted }

func isEditable(permission contracts.PermissionGrantInfoDto) bool { return permission.IsEditable }

func replaceGrants(t *testing.T, client *testkit.Client, path string, previous, granted []string) *testkit.Response {
	t.Helper()
	return client.Do(t, http.MethodPut, path, contracts.UpdatePermissionsDto{
		GrantedNames: append([]string{}, granted...), PreviousGrantedNames: append([]string{}, previous...),
	})
}

// grant reads the grants, then adds some, as the page does.
func grant(t *testing.T, client *testkit.Client, path string, names ...string) *testkit.Response {
	t.Helper()
	previous := namesWhere(getPermissions(t, client, path), isGranted)
	return replaceGrants(t, client, path, previous, slices.Concat(previous, names))
}

// revoke reads the grants, then takes some away.
func revoke(t *testing.T, client *testkit.Client, path string, names ...string) *testkit.Response {
	t.Helper()
	previous := namesWhere(getPermissions(t, client, path), isGranted)
	kept := slices.DeleteFunc(slices.Clone(previous), func(name string) bool { return slices.Contains(names, name) })
	return replaceGrants(t, client, path, previous, kept)
}

// seedAgain does what the next migration of the host does.
func (h *host) seedAgain(t *testing.T) {
	t.Helper()
	h.Seed(t, slices.Concat(h.identity.Descriptor().Seeders, h.permissions.Descriptor().Seeders)...)
}
