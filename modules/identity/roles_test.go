package identity_test

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/modules/identity/contracts"
	"github.com/cairn-go/cairn/modules/identity/shared"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/validation"
)

func TestAnAdministratorCreatesRenamesAndDeletesARole(t *testing.T) {
	t.Parallel()
	admin := newHost(t).administrator(t)

	support := createRole(t, admin, "  Support ")
	createRole(t, admin, "accounting")
	if support.Name != "Support" || support.IsStatic || support.ID == uuid.Nil() {
		t.Errorf("the new role is %+v", support)
	}
	if got, want := roleNames(getRoles(t, admin, rolesPath)), []string{"accounting", "admin", "Support"}; !cmp.Equal(got, want) {
		t.Errorf("the roles are %q, want %q", got, want)
	}

	var renamed contracts.RoleDto
	admin.Do(t, http.MethodPut, rolePath(support.ID), contracts.UpdateRoleDto{Name: "Helpdesk"}).Want(t, http.StatusOK, &renamed)
	if want := (contracts.RoleDto{ID: support.ID, Name: "Helpdesk"}); renamed != want {
		t.Errorf("the renamed role is %+v, want %+v", renamed, want)
	}
	if got, want := roleNames(getRoles(t, admin, rolesPath)), []string{"accounting", "admin", "Helpdesk"}; !cmp.Equal(got, want) {
		t.Errorf("the roles are %q, want %q", got, want)
	}

	admin.Do(t, http.MethodDelete, rolePath(support.ID), nil).Want(t, http.StatusNoContent, nil)
	if got, want := roleNames(getRoles(t, admin, rolesPath)), []string{"accounting", "admin"}; !cmp.Equal(got, want) {
		t.Errorf("the roles are %q, want %q", got, want)
	}
}

func TestARoleNameIsUniqueWhateverItsCase(t *testing.T) {
	t.Parallel()
	admin := newHost(t).administrator(t)
	support := createRole(t, admin, "Support")
	sales := createRole(t, admin, "Sales")

	admin.Do(t, http.MethodPost, rolesPath, contracts.CreateRoleDto{Name: "sUPPORT"}).
		WantProblem(t, http.StatusConflict, shared.CodeRoleNameTaken)
	admin.Do(t, http.MethodPut, rolePath(sales.ID), contracts.UpdateRoleDto{Name: "SUPPORT"}).
		WantProblem(t, http.StatusConflict, shared.CodeRoleNameTaken)

	// Its own name in another case is free.
	admin.Do(t, http.MethodPut, rolePath(support.ID), contracts.UpdateRoleDto{Name: "SUPPORT"}).Want(t, http.StatusOK, nil)
	if got, want := roleNames(getRoles(t, admin, rolesPath)), []string{"admin", "Sales", "SUPPORT"}; !cmp.Equal(got, want) {
		t.Errorf("the roles are %q, want %q", got, want)
	}
}

func TestOneOfTwoSimultaneousRolesOfTheSameNameIsRefused(t *testing.T) {
	t.Parallel()
	admin := newHost(t).administrator(t)
	statuses := make([]int, 2)
	var requests sync.WaitGroup
	for i := range statuses {
		requests.Go(func() {
			statuses[i] = admin.Do(t, http.MethodPost, rolesPath, contracts.CreateRoleDto{Name: "Support"}).Status
		})
	}
	requests.Wait()
	if statuses[0]+statuses[1] != http.StatusCreated+http.StatusConflict {
		t.Errorf("the requests answered %d, want one 201 and one 409", statuses)
	}
}

func TestAnInvalidRoleNameIsRefused(t *testing.T) {
	t.Parallel()
	admin := newHost(t).administrator(t)
	role := createRole(t, admin, "Support")
	for name, test := range map[string]struct{ value, code string }{
		"empty":    {"", codeInvalidInput},
		"too long": {strings.Repeat("é", 257), codeInvalidInput},
		"spaces":   {"   ", validation.CodeRequired},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			admin.Do(t, http.MethodPost, rolesPath, contracts.CreateRoleDto{Name: test.value}).WantProblem(t, http.StatusUnprocessableEntity, test.code)
			admin.Do(t, http.MethodPut, rolePath(role.ID), contracts.UpdateRoleDto{Name: test.value}).WantProblem(t, http.StatusUnprocessableEntity, test.code)
		})
	}
	createRole(t, admin, strings.Repeat("é", 256))
}

func TestTheAdminRoleIsNeitherRenamedNorDeleted(t *testing.T) {
	t.Parallel()
	admin := newHost(t).administrator(t)
	role := roleNamed(t, getRoles(t, admin, rolesPath), "admin")
	if !role.IsStatic {
		t.Error("the admin role is not static")
	}
	admin.Do(t, http.MethodPut, rolePath(role.ID), contracts.UpdateRoleDto{Name: "Admin"}).
		WantProblem(t, http.StatusUnprocessableEntity, shared.CodeStaticRoleRenaming)
	admin.Do(t, http.MethodDelete, rolePath(role.ID), nil).
		WantProblem(t, http.StatusUnprocessableEntity, shared.CodeStaticRoleDeletion)
	// Its own name is no renaming.
	admin.Do(t, http.MethodPut, rolePath(role.ID), contracts.UpdateRoleDto{Name: "admin"}).Want(t, http.StatusOK, nil)
	if got := getRoles(t, admin, rolesPath); len(got) != 1 || got[0] != role {
		t.Errorf("the roles are %+v, want only %+v", got, role)
	}
}

func TestAnUnknownRole(t *testing.T) {
	t.Parallel()
	admin := newHost(t).administrator(t)
	unknown := rolePath(uuid.NewV7())
	admin.Do(t, http.MethodPut, unknown, contracts.UpdateRoleDto{Name: "Support"}).
		WantProblem(t, http.StatusNotFound, shared.CodeRoleNotFound)
	// It is already as the caller wants it.
	admin.Do(t, http.MethodDelete, unknown, nil).Want(t, http.StatusNoContent, nil)
}

type listener module.Descriptor

func (l listener) Descriptor() module.Descriptor { return module.Descriptor(l) }

func TestDeletingARoleTakesItFromItsUsersAndTellsTheOtherModules(t *testing.T) {
	t.Parallel()
	var told []uuid.UUID
	var failure error
	h := newHost(t, listener{Name: "listener", EventHandlers: func(bus *events.Bus) {
		events.Subscribe(bus, func(_ context.Context, event shared.RoleDeleted) error {
			told = append(told, event.ID)
			return failure
		})
	}})
	admin := h.administrator(t)
	support, sales := createRole(t, admin, "Support"), createRole(t, admin, "Sales")
	ada := h.signIn(t, "Ada")
	updateRoles(t, admin, ada, support, sales).Want(t, http.StatusOK, nil)

	// Another module that fails keeps the role, and its users.
	failure = errors.New("the grants cannot be deleted")
	admin.Do(t, http.MethodDelete, rolePath(support.ID), nil).Want(t, http.StatusInternalServerError, nil)
	if got := h.roleIDs(t, ada); len(got) != 2 {
		t.Errorf("after a failed deletion the user has the roles %v, want both", got)
	}

	failure, told = nil, nil
	admin.Do(t, http.MethodDelete, rolePath(support.ID), nil).Want(t, http.StatusNoContent, nil)
	if want := []uuid.UUID{support.ID}; !cmp.Equal(told, want) {
		t.Errorf("the other module was told of %v, want %v", told, want)
	}
	if got, want := h.roleIDs(t, ada), []uuid.UUID{sales.ID}; !cmp.Equal(got, want) {
		t.Errorf("the user has the roles %v, want %v", got, want)
	}
	admin.Do(t, http.MethodDelete, rolePath(sales.ID), nil).Want(t, http.StatusNoContent, nil)
	if got := h.roleIDs(t, ada); len(got) != 0 {
		t.Errorf("the user has the roles %v, want none", got)
	}
}

// A sign-in saves the user, but not the roles as it read them.
func TestASignInDoesNotGiveADeletedRoleBack(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	users := make([]security.User, 5)
	for i := range users {
		users[i] = h.signIn(t, "User "+strconv.Itoa(i))
	}
	for round := range 20 {
		role := createRole(t, admin, "Support")
		for _, user := range users {
			replaceRoles(t, admin, user, nil, []contracts.RoleDto{role}).Want(t, http.StatusOK, nil)
		}
		var requests sync.WaitGroup
		for _, user := range users {
			requests.Go(func() {
				account := contracts.CreateOrUpdateUserDto{Subject: user.Name, Name: user.Name + " of round " + strconv.Itoa(round)}
				if _, err := h.identity.UserIntegration().CreateOrUpdate(t.Context(), account); err != nil {
					t.Errorf("CreateOrUpdate: %v", err)
				}
			})
		}
		requests.Go(func() {
			if got := admin.Do(t, http.MethodDelete, rolePath(role.ID), nil); got.Status != http.StatusNoContent {
				t.Errorf("deleting the role answered %d: %s", got.Status, got.Body)
			}
		})
		requests.Wait()
		for _, user := range users {
			if got := h.roleIDs(t, user); len(got) != 0 {
				t.Fatalf("round %d: a user has the deleted role %v", round, got)
			}
		}
	}
}

// Without the lock on the role, a few of these rounds leave it to a user.
func TestNobodyKeepsARoleDeletedWhileItIsAssigned(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	users := make([]security.User, 5)
	for i := range users {
		users[i] = h.signIn(t, "User "+strconv.Itoa(i))
	}
	for range 20 {
		role := createRole(t, admin, "Support")
		var requests sync.WaitGroup
		for _, user := range users {
			requests.Go(func() {
				if got := replaceRoles(t, admin, user, nil, []contracts.RoleDto{role}); got.Status != http.StatusOK && got.Status != http.StatusNotFound {
					t.Errorf("assigning the role answered %d: %s", got.Status, got.Body)
				}
			})
		}
		requests.Go(func() {
			if got := admin.Do(t, http.MethodDelete, rolePath(role.ID), nil); got.Status != http.StatusNoContent {
				t.Errorf("deleting the role answered %d: %s", got.Status, got.Body)
			}
		})
		requests.Wait()
		for _, user := range users {
			if got := h.roleIDs(t, user); len(got) != 0 {
				t.Fatalf("a user has the deleted role %v", got)
			}
		}
	}
}
