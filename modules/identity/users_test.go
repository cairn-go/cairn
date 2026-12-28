package identity_test

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/modules/identity/contracts"
	"github.com/cairn-go/cairn/modules/identity/shared"
	"github.com/cairn-go/cairn/security"
)

func TestAnAdministratorListsTheUsersWithTheirRoles(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support, sales := createRole(t, admin, "Support"), createRole(t, admin, "Sales")
	ada := h.signInAccount(t, contracts.CreateOrUpdateUserDto{Subject: "1", Name: "Ada", Email: "ada@example.com"})
	bob := h.signIn(t, "Bob")
	updateRoles(t, admin, ada, support, sales).Want(t, http.StatusOK, nil)

	got := getUsers(t, admin, "")
	want := ddd.NewPagedResultDto(3, []contracts.UserDto{
		{ID: ada.ID, Name: "Ada", Email: "ada@example.com", Roles: []contracts.RoleDto{sales, support}},
		{ID: bob.ID, Name: "Bob", Roles: []contracts.RoleDto{}},
		{ID: got.Items[len(got.Items)-1].ID, Name: "The administrator", Roles: []contracts.RoleDto{roleNamed(t, getRoles(t, admin, rolesPath), "admin")}},
	})
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("the users differ (-want +got):\n%s", diff)
	}
}

func TestTheUsersAreFilteredSortedAndPaged(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	for _, account := range []contracts.CreateOrUpdateUserDto{
		{Subject: "1", Name: "Ada Lovelace", Email: "ada@math.example"},
		{Subject: "2", Name: "Alan Turing", Email: "alan@code.example"},
		{Subject: "3", Name: "Grace Hopper", Email: "grace@code.example"},
		{Subject: "4", Name: "100% real_name"},
	} {
		h.signInAccount(t, account)
	}
	for _, test := range []struct {
		query string
		total int64
		want  []string
	}{
		{"?filter=LOVE", 1, []string{"Ada Lovelace"}},
		{"?filter=code.EXAMPLE", 2, []string{"Alan Turing", "Grace Hopper"}},
		{"?filter=%25", 1, []string{"100% real_name"}},
		{"?filter=nobody", 0, []string{}},
		{"?filter=code&sorting=name%20DESC", 2, []string{"Grace Hopper", "Alan Turing"}},
		{"?filter=example&sorting=email%20DESC", 3, []string{"Grace Hopper", "Alan Turing", "Ada Lovelace"}},
		{"?sorting=createdAt&maxResultCount=2", 5, []string{"The administrator", "Ada Lovelace"}},
		{"?sorting=createdAt&maxResultCount=2&skipCount=4", 5, []string{"100% real_name"}},
	} {
		got := getUsers(t, admin, test.query)
		if got.TotalCount != test.total || !cmp.Equal(userNames(got.Items), test.want) {
			t.Errorf("%s gives %q of %d, want %q of %d", test.query, userNames(got.Items), got.TotalCount, test.want, test.total)
		}
	}
	for _, query := range []string{"?sorting=subject", "?maxResultCount=1001", "?filter=" + strings.Repeat("a", 257)} {
		admin.Do(t, http.MethodGet, usersPath+query, nil).Want(t, http.StatusUnprocessableEntity, nil)
	}
}

func TestAnAdministratorReplacesTheRolesOfAUser(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support, sales := createRole(t, admin, "Support"), createRole(t, admin, "Sales")
	ada := h.signIn(t, "Ada")

	for _, want := range [][]contracts.RoleDto{{support}, {sales, support}, {sales}, {}} {
		var updated contracts.UserDto
		updateRoles(t, admin, ada, append(want, want...)...).Want(t, http.StatusOK, &updated)
		if diff := cmp.Diff(contracts.UserDto{ID: ada.ID, Name: "Ada", Roles: want}, updated); diff != "" {
			t.Errorf("the updated user differs (-want +got):\n%s", diff)
		}
		if got := getUsers(t, admin, "?filter=ada").Items[0]; !cmp.Equal(got, updated) {
			t.Errorf("the list has %+v, want %+v", got, updated)
		}
	}

	updateRoles(t, admin, security.User{ID: uuid.NewV7()}, support).WantProblem(t, http.StatusNotFound, shared.CodeUserNotFound)
	updateRoles(t, admin, ada, support, contracts.RoleDto{ID: uuid.NewV7()}).WantProblem(t, http.StatusNotFound, shared.CodeRoleNotFound)
	admin.Do(t, http.MethodPut, userRolesPath(ada.ID), map[string]any{}).WantProblem(t, http.StatusUnprocessableEntity, codeInvalidInput)
	if got := h.roleIDs(t, ada); len(got) != 0 {
		t.Errorf("after refusals the user has the roles %v, want none", got)
	}
}

// Two administrators have the same list on screen.
func TestAChangeMadeFromOutdatedRolesIsRefused(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support, sales := createRole(t, admin, "Support"), createRole(t, admin, "Sales")
	ada := h.signIn(t, "Ada")

	replaceRoles(t, admin, ada, nil, []contracts.RoleDto{sales}).Want(t, http.StatusOK, nil)
	replaceRoles(t, admin, ada, nil, []contracts.RoleDto{support}).WantProblem(t, http.StatusConflict, shared.CodeUserRolesChanged)
	if got, want := h.roleIDs(t, ada), []uuid.UUID{sales.ID}; !slices.Equal(got, want) {
		t.Errorf("the user has the roles %v, want %v", got, want)
	}
	// The order in which they were read does not matter.
	updateRoles(t, admin, ada, sales, support).Want(t, http.StatusOK, nil)
	replaceRoles(t, admin, ada, []contracts.RoleDto{support, sales}, nil).Want(t, http.StatusOK, nil)

	// One of them has since been deleted.
	updateRoles(t, admin, ada, support).Want(t, http.StatusOK, nil)
	admin.Do(t, http.MethodDelete, rolePath(support.ID), nil).Want(t, http.StatusNoContent, nil)
	replaceRoles(t, admin, ada, []contracts.RoleDto{support}, []contracts.RoleDto{support, sales}).
		WantProblem(t, http.StatusConflict, shared.CodeUserRolesChanged)
}

// Grace has every permission, but only the role Support.
func TestAUserAssignsOnlyTheRolesTheyHold(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support, sales := createRole(t, admin, "Support"), createRole(t, admin, "Sales")
	adminRole := roleNamed(t, getRoles(t, admin, rolesPath), "admin")
	grace, ada := h.signIn(t, "Grace"), h.signIn(t, "Ada")
	updateRoles(t, admin, grace, support).Want(t, http.StatusOK, nil)

	if got, want := getRoles(t, h.As(grace), assignablePath), []contracts.RoleDto{support}; !cmp.Equal(got, want) {
		t.Errorf("the user may assign %+v, want %+v", got, want)
	}
	if got, want := getRoles(t, admin, assignablePath), []contracts.RoleDto{adminRole, sales, support}; !cmp.Equal(got, want) {
		t.Errorf("an administrator may assign %+v, want %+v", got, want)
	}

	for _, test := range []struct {
		name          string
		target        security.User
		before, after []contracts.RoleDto
		refused       bool
	}{
		{"give a held role", ada, nil, []contracts.RoleDto{support}, false},
		{"give a held role, keeping another", ada, []contracts.RoleDto{sales}, []contracts.RoleDto{sales, support}, false},
		{"remove a held role, keeping another", ada, []contracts.RoleDto{sales, support}, []contracts.RoleDto{sales}, false},
		{"give another role", ada, nil, []contracts.RoleDto{sales, support}, true},
		{"give the admin role", ada, nil, []contracts.RoleDto{adminRole}, true},
		{"remove another role", ada, []contracts.RoleDto{sales, support}, []contracts.RoleDto{support}, true},
		{"give themselves another role", grace, []contracts.RoleDto{support}, []contracts.RoleDto{support, adminRole}, true},
		{"remove their own role", grace, []contracts.RoleDto{support}, nil, false},
	} {
		updateRoles(t, admin, test.target, test.before...).Want(t, http.StatusOK, nil)
		want := test.after
		if response := updateRoles(t, h.As(grace), test.target, test.after...); test.refused {
			response.WantProblem(t, http.StatusForbidden, shared.CodeRoleNotHeld)
			want = test.before
		} else {
			response.Want(t, http.StatusOK, nil)
		}
		got := h.roleIDs(t, test.target)
		if len(got) != len(want) || slices.ContainsFunc(want, func(role contracts.RoleDto) bool { return !slices.Contains(got, role.ID) }) {
			t.Errorf("%s: the user has the roles %v, want %+v", test.name, got, want)
		}
	}
}

func TestAnAdministratorMayGiveUpTheirOwnRole(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	h.administrator(t)
	user := h.signIn(t, "The administrator")
	updateRoles(t, h.As(user), user).Want(t, http.StatusOK, nil)
	if got := h.roleIDs(t, user); len(got) != 0 {
		t.Errorf("the user has the roles %v, want none", got)
	}
}

func TestEachSignInUpdatesTheUserOfTheAccount(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	users := h.identity.UserIntegration()
	admin := h.administrator(t)
	role := createRole(t, admin, "Support")

	first, err := users.CreateOrUpdate(t.Context(), contracts.CreateOrUpdateUserDto{Subject: "42", Name: " Ada Byron ", Email: "ada@byron.example"})
	if err != nil || !first.Created {
		t.Fatalf("the first sign-in gives %+v, %v", first, err)
	}
	updateRoles(t, admin, security.User{ID: first.ID}, role).Want(t, http.StatusOK, nil)

	for _, account := range []contracts.CreateOrUpdateUserDto{
		{Subject: "42", Name: "Ada Byron", Email: "ada@byron.example"},
		{Subject: "42", Name: "Ada Lovelace", Email: "ada@lovelace.example"},
		{Subject: "42", Name: "Ada Lovelace"},
	} {
		got, err := users.CreateOrUpdate(t.Context(), account)
		if want := (contracts.CreateOrUpdateUserResultDto{ID: first.ID}); err != nil || got != want {
			t.Errorf("another sign-in gives %+v, %v, want %+v", got, err, want)
		}
		want := []contracts.UserDto{{ID: first.ID, Name: account.Name, Email: account.Email, Roles: []contracts.RoleDto{role}}}
		if diff := cmp.Diff(want, getUsers(t, admin, "?filter=ada").Items); diff != "" {
			t.Errorf("the user differs (-want +got):\n%s", diff)
		}
	}

	// Another account may have the same name and email.
	other, err := users.CreateOrUpdate(t.Context(), contracts.CreateOrUpdateUserDto{Subject: "43", Name: "Ada Lovelace", Email: "ada@lovelace.example"})
	if err != nil || !other.Created || other.ID == first.ID {
		t.Errorf("another account gives %+v, %v", other, err)
	}
}

func TestAnInvalidAccountIsRefused(t *testing.T) {
	t.Parallel()
	users := newHost(t).identity.UserIntegration()
	for name, account := range map[string]contracts.CreateOrUpdateUserDto{
		"no subject":       {Name: "Ada"},
		"no name":          {Subject: "42", Name: " "},
		"not an email":     {Subject: "42", Name: "Ada", Email: "ada"},
		"too long a name":  {Subject: "42", Name: strings.Repeat("a", 257)},
		"too long a email": {Subject: "42", Name: "Ada", Email: strings.Repeat("a", 256) + "@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := users.CreateOrUpdate(t.Context(), account); apperror.HTTPStatus(err) != http.StatusUnprocessableEntity {
				t.Errorf("CreateOrUpdate returned %v, want a validation error", err)
			}
		})
	}
}

func TestSimultaneousFirstSignInsGiveOneUser(t *testing.T) {
	t.Parallel()
	users := newHost(t).identity.UserIntegration()
	for round := range 10 {
		account := contracts.CreateOrUpdateUserDto{Subject: strconv.Itoa(round), Name: "Ada"}
		results := make([]contracts.CreateOrUpdateUserResultDto, 5)
		var signIns sync.WaitGroup
		for i := range results {
			signIns.Go(func() {
				var err error
				if results[i], err = users.CreateOrUpdate(t.Context(), account); err != nil {
					t.Errorf("CreateOrUpdate: %v", err)
				}
			})
		}
		signIns.Wait()
		created := 0
		for _, result := range results {
			if result.Created {
				created++
			}
			if result.ID != results[0].ID {
				t.Errorf("the sign-ins gave several users: %+v", results)
			}
		}
		if created != 1 {
			t.Errorf("%d sign-ins created the user, want 1", created)
		}
	}
}

func TestASignInKeepsTheRolesGivenMeanwhile(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	role := createRole(t, admin, "Support")
	ada := h.signIn(t, "Ada")
	previous, want := []uuid.UUID{role.ID}, []uuid.UUID{}
	for i := range 10 {
		previous, want = want, previous
		name := "Ada " + strconv.Itoa(i)
		var requests sync.WaitGroup
		requests.Go(func() {
			if got := admin.Do(t, http.MethodPut, userRolesPath(ada.ID), contracts.UpdateUserRolesDto{RoleIDs: want, PreviousRoleIDs: previous}); got.Status != http.StatusOK {
				t.Errorf("changing the roles answered %d: %s", got.Status, got.Body)
			}
		})
		requests.Go(func() {
			if _, err := h.identity.UserIntegration().CreateOrUpdate(t.Context(), contracts.CreateOrUpdateUserDto{Subject: "Ada", Name: name}); err != nil {
				t.Errorf("CreateOrUpdate: %v", err)
			}
		})
		requests.Wait()
		if got := h.roleIDs(t, ada); !slices.Equal(got, want) {
			t.Fatalf("the user has the roles %v, want %v", got, want)
		}
		if got := getUsers(t, admin, "?filter=ada").Items[0].Name; got != name {
			t.Fatalf("the user's name is %q, want %q", got, name)
		}
	}
}

func TestTheFirstAdministratorGetsTheRoleOutsideTheGuard(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	users := h.identity.UserIntegration()
	ada := h.signIn(t, "Ada")
	role, err := h.identity.RoleIntegration().GetAdminRole(t.Context())
	if err != nil {
		t.Fatalf("GetAdminRole: %v", err)
	}
	for range 2 {
		// The current user does not matter: at a sign-in there is none.
		if err := users.AssignAdminRole(security.WithUser(t.Context(), ada), ada.ID); err != nil {
			t.Fatalf("AssignAdminRole: %v", err)
		}
		if got, want := h.roleIDs(t, ada), []uuid.UUID{role.ID}; !cmp.Equal(got, want) {
			t.Errorf("the user has the roles %v, want %v", got, want)
		}
	}
	if err := users.AssignAdminRole(t.Context(), uuid.NewV7()); apperror.HTTPStatus(err) != http.StatusNotFound {
		t.Errorf("for an unknown user, AssignAdminRole returned %v", err)
	}
	if got := h.roleIDs(t, security.User{ID: uuid.NewV7()}); len(got) != 0 {
		t.Errorf("an unknown user has the roles %v", got)
	}
}
