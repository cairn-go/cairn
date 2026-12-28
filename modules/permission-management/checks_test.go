package permissionmanagement_test

import (
	"net/http"
	"slices"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/modules/permission-management/contracts"
	"github.com/cairn-go/cairn/modules/permission-management/shared"
	"github.com/cairn-go/cairn/security"
)

func TestEveryOperationRequiresThePermissionToGrant(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	ada := h.signIn(t, "Ada")
	// Everything but the permission.
	others := slices.DeleteFunc(slices.Clone(everyPermission), func(name string) bool { return name == contracts.PermissionGrant })
	grant(t, admin, userGrants(ada), others...).Want(t, http.StatusNoContent, nil)
	operations := []struct {
		method, path string
		body         any
		want         int
	}{
		{http.MethodGet, roleGrants(support), nil, http.StatusOK},
		{http.MethodPut, roleGrants(support), contracts.UpdatePermissionsDto{GrantedNames: []string{}, PreviousGrantedNames: []string{}}, http.StatusNoContent},
		{http.MethodGet, rolesPath, nil, http.StatusOK},
		{http.MethodGet, usersPath, nil, http.StatusOK},
	}
	for _, operation := range operations {
		h.Do(t, operation.method, operation.path, operation.body).WantProblem(t, http.StatusUnauthorized, security.CodeUnauthenticated)
		h.As(ada).Do(t, operation.method, operation.path, operation.body).
			WantProblem(t, http.StatusForbidden, authorization.CodePermissionNotGranted)
	}
	// It is enough: Ada needs none of identity's permissions.
	bob := h.signIn(t, "Bob")
	grant(t, admin, userGrants(bob), contracts.PermissionGrant).Want(t, http.StatusNoContent, nil)
	for _, operation := range operations {
		h.As(bob).Do(t, operation.method, operation.path, operation.body).Want(t, operation.want, nil)
	}
}

func TestTheNamesOfWhatAUserMayDo(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support, sales := createRole(t, admin, "Support"), createRole(t, admin, "Sales")
	ada, bob := h.signIn(t, "Ada"), h.signIn(t, "Bob")
	giveRoles(t, admin, ada, support, sales)
	grant(t, admin, roleGrants(support), "Library.Authors").Want(t, http.StatusNoContent, nil)
	grant(t, admin, roleGrants(sales), "Library.Books.Delete").Want(t, http.StatusNoContent, nil)
	grant(t, admin, userGrants(ada), "Identity.Users", "Library.Authors").Want(t, http.StatusNoContent, nil)

	want := []string{"Identity.Users", "Library.Books", "Library.Books.Delete", "Library.Authors"}
	if got := h.grantedNames(t, ada); !cmp.Equal(got, want) {
		t.Errorf("Ada has %q, want %q", got, want)
	}
	for _, name := range everyPermission {
		if got := h.isGranted(t, ada, name); got != slices.Contains(want, name) {
			t.Errorf("the checker answers %t for %s", got, name)
		}
	}
	for name, user := range map[string]security.User{"without a grant": bob, "unknown": {ID: uuid.NewV7()}} {
		// Not nil, which JSON writes null.
		if got := h.grantedNames(t, user); got == nil || len(got) != 0 {
			t.Errorf("a user %s has %#v, want an empty list", name, got)
		}
	}
	if granted, err := h.permissions.Checker().IsGranted(t.Context(), "Library.Authors"); granted || err != nil {
		t.Errorf("for an anonymous caller, the checker answers %t, %v", granted, err)
	}
}

// The API always grants a parent with its child. A new version of a module may put
// a parent above a permission that is already granted, or remove one: the rows are
// written here as that version would find them.
func TestAGrantFromAnOlderVersionNeedsItsParent(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	ada := h.signIn(t, "Ada")
	giveRoles(t, admin, ada, support)
	for _, name := range []string{"Library.Books.Delete", "Library.Films"} {
		const insert = "INSERT INTO permission_management_grants (id, provider_name, provider_key, name) VALUES ($1, $2, $3, $4)"
		if _, err := h.db.ExecContext(t.Context(), insert, uuid.NewV7().String(), shared.ProviderUser, ada.ID.String(), name); err != nil {
			t.Fatalf("insert a grant: %v", err)
		}
	}
	if got := h.grantedNames(t, ada); len(got) != 0 {
		t.Errorf("Ada has %q, want nothing", got)
	}
	if h.isGranted(t, ada, "Library.Films") {
		t.Error("Ada has a permission that is not defined")
	}

	// The parent may come from elsewhere: here, from her role.
	grant(t, admin, roleGrants(support), "Library.Books").Want(t, http.StatusNoContent, nil)
	if got, want := h.grantedNames(t, ada), []string{"Library.Books", "Library.Books.Delete"}; !cmp.Equal(got, want) {
		t.Errorf("Ada has %q, want %q", got, want)
	}

	// The undefined one is neither shown nor in the way of a change.
	grant(t, admin, userGrants(ada), "Library.Authors").Want(t, http.StatusNoContent, nil)
	if got, want := namesWhere(getPermissions(t, admin, userGrants(ada)), isGranted), []string{"Library.Books.Delete", "Library.Authors"}; !cmp.Equal(got, want) {
		t.Errorf("Ada is granted %q, want %q", got, want)
	}
}

func TestTheRoleAdminHasEveryPermission(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	granted := func() []string { return namesWhere(getPermissions(t, admin, roleGrants(h.adminRole)), isGranted) }
	// library comes after permission-management in the host.
	if got := granted(); !cmp.Equal(got, everyPermission) {
		t.Errorf("the role admin is granted %q, want %q", got, everyPermission)
	}

	// One is taken away, and a new version brings another one.
	revoke(t, admin, roleGrants(h.adminRole), "Library.Books").Want(t, http.StatusNoContent, nil)
	if err := h.registry.Add(authorization.PermissionGroup{Name: "Shop", Permissions: []authorization.Permission{{Name: "Shop.Orders"}}}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	for range 2 {
		h.seedAgain(t)
		if got, want := granted(), append(slices.Clone(everyPermission), "Shop.Orders"); !cmp.Equal(got, want) {
			t.Errorf("after another migration the role admin is granted %q, want %q", got, want)
		}
	}
}
