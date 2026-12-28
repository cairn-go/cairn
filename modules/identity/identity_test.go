package identity_test

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/modules/identity"
	"github.com/cairn-go/cairn/modules/identity/contracts"
	"github.com/cairn-go/cairn/modules/identity/shared"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/testkit"
	"github.com/cairn-go/cairn/uow"
)

const (
	rolesPath      = "/api/identity/roles"
	usersPath      = "/api/identity/users"
	assignablePath = usersPath + "/assignable-roles"
)

// codeInvalidInput is the code of what cairn/web refuses before the module sees it.
const codeInvalidInput = "Web:InvalidInput"

var postgres testkit.Postgres

func TestMain(m *testing.M) { os.Exit(postgres.Run(m)) }

// A host serves identity, with other modules that listen to it if a test needs
// some. It grants every permission, until the test calls Checker.Use.
type host struct {
	*testkit.Host
	identity    *identity.Module
	permissions *authorization.Registry
	uow         *uow.Runner
	db          *sql.DB
}

func newHost(t *testing.T, others ...module.Module) *host {
	t.Helper()
	h := &host{}
	h.Host = testkit.NewHost(t, &postgres, func(services testkit.Services) (_ []module.Module, err error) {
		h.permissions, h.uow, h.db = services.Permissions, services.UnitOfWork, services.DB
		h.identity, err = identity.New(identity.Config{
			DB: services.DB, UnitOfWork: services.UnitOfWork, Checker: services.Checker, Now: time.Now,
		})
		return append([]module.Module{h.identity}, others...), err
	})
	return h
}

// signIn gives an account its local user, as the account module does. The account
// has the name as its subject too, and no email.
func (h *host) signIn(t *testing.T, name string) security.User {
	t.Helper()
	return h.signInAccount(t, contracts.CreateOrUpdateUserDto{Subject: name, Name: name})
}

func (h *host) signInAccount(t *testing.T, account contracts.CreateOrUpdateUserDto) security.User {
	t.Helper()
	result, err := h.identity.UserIntegration().CreateOrUpdate(t.Context(), account)
	if err != nil {
		t.Fatalf("CreateOrUpdate: %v", err)
	}
	return security.User{ID: result.ID, Name: account.Name, Email: account.Email}
}

// administrator signs a user in who has the role admin.
func (h *host) administrator(t *testing.T) *testkit.Client {
	t.Helper()
	user := h.signIn(t, "The administrator")
	if err := h.identity.UserIntegration().AssignAdminRole(t.Context(), user.ID); err != nil {
		t.Fatalf("AssignAdminRole: %v", err)
	}
	return h.As(user)
}

func (h *host) roleIDs(t *testing.T, user security.User) []uuid.UUID {
	t.Helper()
	ids, err := h.identity.UserIntegration().GetRoleIDs(t.Context(), user.ID)
	if err != nil {
		t.Fatalf("GetRoleIDs: %v", err)
	}
	return ids
}

func createRole(t *testing.T, client *testkit.Client, name string) contracts.RoleDto {
	t.Helper()
	var role contracts.RoleDto
	client.Do(t, http.MethodPost, rolesPath, contracts.CreateRoleDto{Name: name}).Want(t, http.StatusCreated, &role)
	return role
}

func getRoles(t *testing.T, client *testkit.Client, path string) []contracts.RoleDto {
	t.Helper()
	var list ddd.ListResultDto[contracts.RoleDto]
	client.Do(t, http.MethodGet, path, nil).Want(t, http.StatusOK, &list)
	return list.Items
}

func getUsers(t *testing.T, client *testkit.Client, query string) ddd.PagedResultDto[contracts.UserDto] {
	t.Helper()
	var page ddd.PagedResultDto[contracts.UserDto]
	client.Do(t, http.MethodGet, usersPath+query, nil).Want(t, http.StatusOK, &page)
	return page
}

func rolePath(id uuid.UUID) string { return rolesPath + "/" + id.String() }

func userRolesPath(id uuid.UUID) string { return usersPath + "/" + id.String() + "/roles" }

// updateRoles reads the user's roles, then replaces them, as the page does.
func updateRoles(t *testing.T, client *testkit.Client, user security.User, roles ...contracts.RoleDto) *testkit.Response {
	t.Helper()
	var previous []contracts.RoleDto
	for _, listed := range getUsers(t, client, "?maxResultCount=1000").Items {
		if listed.ID == user.ID {
			previous = listed.Roles
		}
	}
	return replaceRoles(t, client, user, previous, roles)
}

func replaceRoles(t *testing.T, client *testkit.Client, user security.User, previous, roles []contracts.RoleDto) *testkit.Response {
	t.Helper()
	return client.Do(t, http.MethodPut, userRolesPath(user.ID),
		contracts.UpdateUserRolesDto{RoleIDs: idsOf(roles), PreviousRoleIDs: idsOf(previous)})
}

func idsOf(roles []contracts.RoleDto) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(roles))
	for _, role := range roles {
		ids = append(ids, role.ID)
	}
	return ids
}

func roleNames(roles []contracts.RoleDto) []string {
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		names = append(names, role.Name)
	}
	return names
}

func userNames(users []contracts.UserDto) []string {
	names := make([]string, 0, len(users))
	for i := range users {
		names = append(names, users[i].Name)
	}
	return names
}

func roleNamed(t *testing.T, roles []contracts.RoleDto, name string) contracts.RoleDto {
	t.Helper()
	at := slices.IndexFunc(roles, func(role contracts.RoleDto) bool { return role.Name == name })
	if at < 0 {
		t.Fatalf("there is no role %s among %q", name, roleNames(roles))
	}
	return roles[at]
}

// granted is a real checker, but for the grants, which permission-management keeps.
type granted struct {
	registry *authorization.Registry
	names    []string
}

func (g granted) IsGranted(_ context.Context, name string) (bool, error) {
	return g.registry.IsEffective(name, func(name string) bool { return slices.Contains(g.names, name) }), nil
}

func TestEachOperationRequiresItsPermission(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	user := h.signIn(t, "Ada")
	role := createRole(t, admin, "Support")
	deleted := createRole(t, admin, "Deleted")

	for _, test := range []struct {
		method, path string
		body         any
		permission   string
		parent       string
		want         int
	}{
		{http.MethodGet, usersPath, nil, "Identity.Users", "", http.StatusOK},
		{http.MethodGet, assignablePath, nil, "Identity.Users.ManageRoles", "Identity.Users", http.StatusOK},
		{http.MethodPut, userRolesPath(user.ID), contracts.UpdateUserRolesDto{RoleIDs: []uuid.UUID{role.ID}, PreviousRoleIDs: []uuid.UUID{}}, "Identity.Users.ManageRoles", "Identity.Users", http.StatusOK},
		{http.MethodGet, rolesPath, nil, "Identity.Roles", "", http.StatusOK},
		{http.MethodPost, rolesPath, contracts.CreateRoleDto{Name: "Sales"}, "Identity.Roles.Create", "Identity.Roles", http.StatusCreated},
		{http.MethodPut, rolePath(role.ID), contracts.UpdateRoleDto{Name: "Helpdesk"}, "Identity.Roles.Update", "Identity.Roles", http.StatusOK},
		{http.MethodDelete, rolePath(deleted.ID), nil, "Identity.Roles.Delete", "Identity.Roles", http.StatusNoContent},
	} {
		// One after the other: they share the host's checker.
		h.Do(t, test.method, test.path, test.body).WantProblem(t, http.StatusUnauthorized, security.CodeUnauthenticated)

		others := []string{"Identity.Users", "Identity.Users.ManageRoles", "Identity.Roles", "Identity.Roles.Create", "Identity.Roles.Update", "Identity.Roles.Delete"}
		others = slices.DeleteFunc(others, func(name string) bool { return name == test.permission })
		h.Checker.Use(granted{h.permissions, others})
		admin.Do(t, test.method, test.path, test.body).WantProblem(t, http.StatusForbidden, authorization.CodePermissionNotGranted)

		h.Checker.Use(granted{h.permissions, []string{test.permission, test.parent}})
		admin.Do(t, test.method, test.path, test.body).Want(t, test.want, nil)
	}
}

func TestSeedingAgainKeepsTheAdminRole(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	before, err := h.identity.RoleIntegration().GetAdminRole(t.Context())
	if err != nil {
		t.Fatalf("GetAdminRole: %v", err)
	}
	if before.Name != shared.AdminRoleName || !before.IsStatic {
		t.Errorf("the admin role is %+v", before)
	}
	h.Seed(t, h.identity.Descriptor().Seeders...)
	if got := getRoles(t, h.administrator(t), rolesPath); len(got) != 1 || got[0] != before {
		t.Errorf("the roles are %+v, want only %+v", got, before)
	}
}
