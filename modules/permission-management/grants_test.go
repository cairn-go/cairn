package permissionmanagement_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/events"
	identityshared "github.com/cairn-go/cairn/modules/identity/shared"
	"github.com/cairn-go/cairn/modules/permission-management/contracts"
	"github.com/cairn-go/cairn/modules/permission-management/shared"
	"github.com/cairn-go/cairn/security"
)

// codeInvalidInput is the code of what cairn/web refuses before the module sees it.
const codeInvalidInput = "Web:InvalidInput"

func TestTheDefinitionsAreListedByModuleWithTheirParents(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	grant(t, admin, roleGrants(support), "Library.Books").Want(t, http.StatusNoContent, nil)

	got := getPermissions(t, admin, roleGrants(support))

	permission := func(name, parent string, granted bool) contracts.PermissionGrantInfoDto {
		return contracts.PermissionGrantInfoDto{Name: name, ParentName: parent, IsGranted: granted, GrantedByRoles: []string{}, IsEditable: true}
	}
	want := contracts.GetPermissionListResultDto{EntityDisplayName: "Support", Groups: []contracts.PermissionGroupDto{
		{Name: "Identity", Permissions: []contracts.PermissionGrantInfoDto{
			permission("Identity.Users", "", false),
			permission("Identity.Users.ManageRoles", "Identity.Users", false),
			permission("Identity.Roles", "", false),
			permission("Identity.Roles.Create", "Identity.Roles", false),
			permission("Identity.Roles.Update", "Identity.Roles", false),
			permission("Identity.Roles.Delete", "Identity.Roles", false),
		}},
		{Name: "PermissionManagement", Permissions: []contracts.PermissionGrantInfoDto{
			permission("PermissionManagement.Grant", "", false),
		}},
		{Name: "Library", Permissions: []contracts.PermissionGrantInfoDto{
			permission("Library.Books", "", true),
			permission("Library.Books.Update", "Library.Books", false),
			permission("Library.Books.Update.Price", "Library.Books.Update", false),
			permission("Library.Books.Delete", "Library.Books", false),
			permission("Library.Authors", "", false),
		}},
	}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("the permissions (-want +got):\n%s", diff)
	}
}

func TestAPermissionOfARoleIsThatOfItsUsers(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	ada, bob, eve := h.signIn(t, "Ada"), h.signIn(t, "Bob"), h.signIn(t, "Eve")
	giveRoles(t, admin, ada, support)
	giveRoles(t, admin, bob, support)
	h.As(ada).Do(t, http.MethodGet, identityRolesPath, nil).WantProblem(t, http.StatusForbidden, authorization.CodePermissionNotGranted)

	grant(t, admin, roleGrants(support), "Identity.Roles").Want(t, http.StatusNoContent, nil)
	for _, user := range []security.User{ada, bob} {
		h.As(user).Do(t, http.MethodGet, identityRolesPath, nil).Want(t, http.StatusOK, nil)
	}
	h.As(eve).Do(t, http.MethodGet, identityRolesPath, nil).WantProblem(t, http.StatusForbidden, authorization.CodePermissionNotGranted)

	revoke(t, admin, roleGrants(support), "Identity.Roles").Want(t, http.StatusNoContent, nil)
	for _, user := range []security.User{ada, bob} {
		h.As(user).Do(t, http.MethodGet, identityRolesPath, nil).WantProblem(t, http.StatusForbidden, authorization.CodePermissionNotGranted)
	}
}

func TestAPermissionOfAUserIsTheirsAlone(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	ada, bob := h.signIn(t, "Ada"), h.signIn(t, "Bob")
	giveRoles(t, admin, ada, support)
	giveRoles(t, admin, bob, support)
	grant(t, admin, roleGrants(support), "Library.Authors", "Library.Books").Want(t, http.StatusNoContent, nil)

	// A user may be granted what a role already gives them.
	grant(t, admin, userGrants(ada), "Identity.Roles", "Library.Authors").Want(t, http.StatusNoContent, nil)

	h.As(ada).Do(t, http.MethodGet, identityRolesPath, nil).Want(t, http.StatusOK, nil)
	h.As(bob).Do(t, http.MethodGet, identityRolesPath, nil).WantProblem(t, http.StatusForbidden, authorization.CodePermissionNotGranted)
	list := getPermissions(t, admin, userGrants(ada))
	if list.EntityDisplayName != "Ada" {
		t.Errorf("the permissions are those of %q, want Ada", list.EntityDisplayName)
	}
	if got, want := namesWhere(list, isGranted), []string{"Identity.Roles", "Library.Authors"}; !cmp.Equal(got, want) {
		t.Errorf("Ada is granted %q, want %q", got, want)
	}
	fromSupport := func(permission contracts.PermissionGrantInfoDto) bool {
		return cmp.Equal(permission.GrantedByRoles, []string{"Support"})
	}
	if got, want := namesWhere(list, fromSupport), []string{"Library.Books", "Library.Authors"}; !cmp.Equal(got, want) {
		t.Errorf("Ada has %q from her role, want %q", got, want)
	}

	revoke(t, admin, userGrants(ada), "Library.Authors").Want(t, http.StatusNoContent, nil)
	if !h.isGranted(t, ada, "Library.Authors") {
		t.Error("Ada lost what her role gives her")
	}
}

func TestGrantingAChildGrantsItsAncestorsAndRevokingAParentItsDescendants(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	for _, step := range []struct {
		name              string
		previous, granted []string
		want              []string
	}{
		{"a grandchild", nil, []string{"Library.Books.Update.Price"}, []string{"Library.Books", "Library.Books.Update", "Library.Books.Update.Price"}},
		{
			"a sibling",
			[]string{"Library.Books", "Library.Books.Update", "Library.Books.Update.Price"},
			[]string{"Library.Books", "Library.Books.Update", "Library.Books.Update.Price", "Library.Books.Delete"},
			[]string{"Library.Books", "Library.Books.Update", "Library.Books.Update.Price", "Library.Books.Delete"},
		},
		{
			"not the middle one",
			[]string{"Library.Books", "Library.Books.Update", "Library.Books.Update.Price", "Library.Books.Delete"},
			[]string{"Library.Books", "Library.Books.Update.Price", "Library.Books.Delete"},
			[]string{"Library.Books", "Library.Books.Delete"},
		},
		{"not the parent, and another child", []string{"Library.Books", "Library.Books.Delete"}, []string{"Library.Books.Update", "Library.Authors"}, []string{"Library.Authors"}},
	} {
		replaceGrants(t, admin, roleGrants(support), step.previous, step.granted).Want(t, http.StatusNoContent, nil)
		if got := namesWhere(getPermissions(t, admin, roleGrants(support)), isGranted); !cmp.Equal(got, step.want) {
			t.Errorf("%s: the role is granted %q, want %q", step.name, got, step.want)
		}
	}
}

func TestSavingTheSameGrantsChangesNothing(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	names := []string{"Library.Books", "Library.Authors"}
	replaceGrants(t, admin, roleGrants(support), nil, append(names, names...)).Want(t, http.StatusNoContent, nil)
	replaceGrants(t, admin, roleGrants(support), names, names).Want(t, http.StatusNoContent, nil)
	if got := namesWhere(getPermissions(t, admin, roleGrants(support)), isGranted); !cmp.Equal(got, names) {
		t.Errorf("the role is granted %q, want %q", got, names)
	}
}

func TestInvalidChangesAreRefused(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	unknownUser := security.User{ID: uuid.NewV7()}
	for name, test := range map[string]struct {
		path   string
		status int
		code   string
	}{
		"unknown role":      {roleGrants(uuid.NewV7()), http.StatusNotFound, identityshared.CodeRoleNotFound},
		"unknown user":      {userGrants(unknownUser), http.StatusNotFound, identityshared.CodeUserNotFound},
		"unknown provider":  {grantsPath("C", support), http.StatusUnprocessableEntity, codeInvalidInput},
		"no provider key":   {permissionsPath + "?providerName=R", http.StatusUnprocessableEntity, codeInvalidInput},
		"no provider name":  {permissionsPath + "?providerKey=" + support.String(), http.StatusUnprocessableEntity, codeInvalidInput},
		"key that is no id": {permissionsPath + "?providerName=R&providerKey=admin", http.StatusUnprocessableEntity, codeInvalidInput},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			admin.Do(t, http.MethodGet, test.path, nil).WantProblem(t, test.status, test.code)
			replaceGrants(t, admin, test.path, nil, []string{"Library.Books"}).WantProblem(t, test.status, test.code)
		})
	}

	// Nothing of the change is saved.
	for _, unknown := range []string{"Library.Films", "library.books", "Library", "", strings.Repeat("é", 129)} {
		replaceGrants(t, admin, roleGrants(support), nil, []string{"Library.Books", unknown}).
			WantProblem(t, http.StatusUnprocessableEntity, shared.CodeUnknownPermission)
	}
	if got := namesWhere(getPermissions(t, admin, roleGrants(support)), isGranted); len(got) != 0 {
		t.Errorf("the role is granted %q, want nothing", got)
	}
}

func TestNobodyGrantsOrRevokesWhatTheyDoNotHold(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support, sales := createRole(t, admin, "Support"), createRole(t, admin, "Sales")
	ada, bob := h.signIn(t, "Ada"), h.signIn(t, "Bob")
	giveRoles(t, admin, ada, support)
	// Ada holds these, one from her role and the others herself.
	grant(t, admin, roleGrants(support), "PermissionManagement.Grant").Want(t, http.StatusNoContent, nil)
	grant(t, admin, userGrants(ada), "Library.Books.Delete").Want(t, http.StatusNoContent, nil)
	held := []string{"PermissionManagement.Grant", "Library.Books", "Library.Books.Delete"}
	if got := namesWhere(getPermissions(t, h.As(ada), roleGrants(sales)), isEditable); !cmp.Equal(got, held) {
		t.Errorf("Ada may change %q, want %q", got, held)
	}

	refused := func(path string, previous, granted []string, about string) {
		t.Helper()
		problem := replaceGrants(t, h.As(ada), path, previous, granted).WantProblem(t, http.StatusForbidden, shared.CodePermissionNotHeld)
		if problem.Details["permission"] != about {
			t.Errorf("the refusal is about %v, want %s", problem.Details["permission"], about)
		}
		if got := namesWhere(getPermissions(t, admin, path), isGranted); !cmp.Equal(got, append([]string{}, previous...)) {
			t.Errorf("the grants are %q, want still %q", got, previous)
		}
	}
	// The change is refused as a whole, whoever it is for.
	refused(roleGrants(sales), nil, []string{"Library.Books", "Library.Authors"}, "Library.Authors")
	refused(userGrants(bob), nil, []string{"Identity.Roles"}, "Identity.Roles")
	refused(userGrants(ada), []string{"Library.Books", "Library.Books.Delete"}, []string{"Library.Books", "Library.Books.Delete", "Library.Authors"}, "Library.Authors")

	replaceGrants(t, h.As(ada), roleGrants(sales), nil, []string{"Library.Books.Delete"}).Want(t, http.StatusNoContent, nil)
	grant(t, admin, roleGrants(sales), "Library.Authors", "Library.Books.Update").Want(t, http.StatusNoContent, nil)
	granted := []string{"Library.Books", "Library.Books.Update", "Library.Books.Delete", "Library.Authors"}
	refused(roleGrants(sales), granted, []string{"Library.Books", "Library.Books.Update", "Library.Books.Delete"}, "Library.Authors")
	// Ada holds the parent, but not a child that would go with it.
	refused(roleGrants(sales), granted, []string{"Library.Authors"}, "Library.Books.Update")
	// What she does not change does not matter.
	replaceGrants(t, h.As(ada), roleGrants(sales), granted, []string{"Library.Books", "Library.Books.Update", "Library.Authors"}).
		Want(t, http.StatusNoContent, nil)
}

func TestAnAdministratorGrantsEvenWhatTheRoleAdminHasLost(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	revoke(t, admin, roleGrants(h.adminRole), "Library.Authors").Want(t, http.StatusNoContent, nil)

	if got := namesWhere(getPermissions(t, admin, roleGrants(support)), isEditable); !cmp.Equal(got, everyPermission) {
		t.Errorf("the administrator may change %q, want %q", got, everyPermission)
	}
	grant(t, admin, roleGrants(support), "Library.Authors").Want(t, http.StatusNoContent, nil)
	grant(t, admin, roleGrants(h.adminRole), "Library.Authors").Want(t, http.StatusNoContent, nil)
}

func TestAChangeMadeFromOutdatedGrantsIsRefused(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	grant(t, admin, roleGrants(support), "Library.Books").Want(t, http.StatusNoContent, nil)

	for name, previous := range map[string][]string{
		"one missing": {}, "one more": {"Library.Books", "Library.Authors"}, "another one": {"Library.Authors"},
	} {
		replaceGrants(t, admin, roleGrants(support), previous, []string{"Library.Authors"}).
			WantProblem(t, http.StatusConflict, shared.CodeGrantsChanged)
		if got, want := namesWhere(getPermissions(t, admin, roleGrants(support)), isGranted), []string{"Library.Books"}; !cmp.Equal(got, want) {
			t.Errorf("%s: the role is granted %q, want %q", name, got, want)
		}
	}
}

// Both start from the same grants. The second to be served must not undo the first,
// even when the role has no grant yet, hence no row to lock.
func TestOneOfTwoSimultaneousChangesIsRefused(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	wanted := []string{"Library.Books", "Library.Authors"}
	for range 10 {
		role := createRole(t, admin, "Role "+uuid.NewV7().String())
		statuses := make([]int, len(wanted))
		var requests sync.WaitGroup
		for i, name := range wanted {
			requests.Go(func() {
				statuses[i] = replaceGrants(t, admin, roleGrants(role), nil, []string{name}).Status
			})
		}
		requests.Wait()
		saved := slices.Index(statuses, http.StatusNoContent)
		if saved < 0 || statuses[1-saved] != http.StatusConflict {
			t.Fatalf("the requests answered %d, want one 204 and one 409", statuses)
		}
		if got, want := namesWhere(getPermissions(t, admin, roleGrants(role)), isGranted), []string{wanted[saved]}; !cmp.Equal(got, want) {
			t.Fatalf("the role is granted %q, want %q", got, want)
		}
	}
}

func TestTheGrantsOfARoleGoWithIt(t *testing.T) {
	t.Parallel()
	var failure error
	h := newHost(t, descriptor{Name: "listener", EventHandlers: func(bus *events.Bus) {
		events.Subscribe(bus, func(context.Context, identityshared.RoleDeleted) error { return failure })
	}})
	admin := h.administrator(t)
	support, sales := createRole(t, admin, "Support"), createRole(t, admin, "Sales")
	for _, role := range []uuid.UUID{support, sales} {
		grant(t, admin, roleGrants(role), "Library.Books", "Library.Authors").Want(t, http.StatusNoContent, nil)
	}
	remove := func() int { return admin.Do(t, http.MethodDelete, identityRolesPath+"/"+support.String(), nil).Status }

	// They stay when the role does, because another module failed.
	failure = errors.New("no deletion")
	if status := remove(); status != http.StatusInternalServerError {
		t.Fatalf("the deletion answered %d, want 500", status)
	}
	if got := h.storedGrants(t, support); got != 2 {
		t.Errorf("after a failed deletion the role has %d grants, want 2", got)
	}

	failure = nil
	if status := remove(); status != http.StatusNoContent {
		t.Fatalf("the deletion answered %d, want 204", status)
	}
	if got := h.storedGrants(t, support); got != 0 {
		t.Errorf("the deleted role has %d grants, want none", got)
	}
	if got := h.storedGrants(t, sales); got != 2 {
		t.Errorf("the other role has %d grants, want 2", got)
	}
}

// Without the lock on the role, some of these rounds leave a grant behind.
func TestARoleDeletedWhileItIsGrantedKeepsNoGrant(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	for range 20 {
		role := createRole(t, admin, "Support")
		var requests sync.WaitGroup
		requests.Go(func() {
			got := replaceGrants(t, admin, roleGrants(role), nil, []string{"Library.Books"})
			if got.Status != http.StatusNoContent && got.Status != http.StatusNotFound {
				t.Errorf("granting answered %d: %s", got.Status, got.Body)
			}
		})
		requests.Go(func() {
			if got := admin.Do(t, http.MethodDelete, identityRolesPath+"/"+role.String(), nil); got.Status != http.StatusNoContent {
				t.Errorf("deleting the role answered %d: %s", got.Status, got.Body)
			}
		})
		requests.Wait()
		if got := h.storedGrants(t, role); got != 0 {
			t.Fatalf("the deleted role has %d grants, want none", got)
		}
	}
}

func TestARenamedRoleKeepsItsGrants(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	grant(t, admin, roleGrants(support), "Library.Books").Want(t, http.StatusNoContent, nil)
	admin.Do(t, http.MethodPut, identityRolesPath+"/"+support.String(), map[string]string{"name": "Helpdesk"}).Want(t, http.StatusOK, nil)

	list := getPermissions(t, admin, roleGrants(support))
	if got, want := namesWhere(list, isGranted), []string{"Library.Books"}; list.EntityDisplayName != "Helpdesk" || !cmp.Equal(got, want) {
		t.Errorf("%s is granted %q, want %q for Helpdesk", list.EntityDisplayName, got, want)
	}
}

func TestTheRolesAndTheUsersToChooseFrom(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	ada := h.signIn(t, "Ada")
	h.signIn(t, "Bob")

	var roles ddd.ListResultDto[contracts.RoleLookupDto]
	admin.Do(t, http.MethodGet, rolesPath, nil).Want(t, http.StatusOK, &roles)
	if diff := cmp.Diff([]contracts.RoleLookupDto{{ID: h.adminRole, Name: "admin"}, {ID: support, Name: "Support"}}, roles.Items); diff != "" {
		t.Errorf("the roles (-want +got):\n%s", diff)
	}

	var users ddd.PagedResultDto[contracts.UserLookupDto]
	admin.Do(t, http.MethodGet, usersPath+"?maxResultCount=1", nil).Want(t, http.StatusOK, &users)
	want := []contracts.UserLookupDto{{ID: ada.ID, Name: "Ada", Email: "Ada@example.com"}}
	if diff := cmp.Diff(want, users.Items); diff != "" || users.TotalCount != 3 {
		t.Errorf("the first of %d users, want 3 (-want +got):\n%s", users.TotalCount, diff)
	}
	admin.Do(t, http.MethodGet, usersPath+"?filter=bob@&sorting=email", nil).Want(t, http.StatusOK, &users)
	if users.TotalCount != 1 || users.Items[0].Name != "Bob" {
		t.Errorf("the search found %+v, want Bob", users)
	}
}
