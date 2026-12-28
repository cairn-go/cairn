package identity_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/modules/identity"
	"github.com/cairn-go/cairn/modules/identity/contracts"
	"github.com/cairn-go/cairn/modules/identity/shared"
	"github.com/cairn-go/cairn/uow"
)

func TestOtherModulesFindTheRolesAndTheUsers(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	ada := h.signIn(t, "Ada")
	updateRoles(t, admin, ada, support).Want(t, http.StatusOK, nil)
	// They ask without a signed-in user.
	roles, users := h.identity.RoleIntegration(), h.identity.UserIntegration()

	list, err := roles.GetList(t.Context())
	if got, want := roleNames(list.Items), []string{"admin", "Support"}; err != nil || !cmp.Equal(got, want) {
		t.Errorf("the roles are %q, %v, want %q", got, err, want)
	}
	if role, err := roles.Get(t.Context(), support.ID); err != nil || role.Name != "Support" {
		t.Errorf("the role is %+v, %v, want Support", role, err)
	}
	if user, err := users.Get(t.Context(), ada.ID); err != nil || user.Name != "Ada" || !cmp.Equal(roleNames(user.Roles), []string{"Support"}) {
		t.Errorf("the user is %+v, %v, want Ada with the role Support", user, err)
	}
	page, err := users.GetList(t.Context(), contracts.GetUserListInput{
		PagedAndSortedResultRequestDto: ddd.PagedAndSortedResultRequestDto{MaxResultCount: 10}, Filter: "ada",
	})
	if got, want := userNames(page.Items), []string{"Ada"}; err != nil || !cmp.Equal(got, want) {
		t.Errorf("the users are %q, %v, want %q", got, err, want)
	}

	_, roleErr := roles.Get(t.Context(), uuid.NewV7())
	_, userErr := users.Get(t.Context(), uuid.NewV7())
	lockErr := h.uow.Do(t.Context(), func(ctx context.Context) error { return roles.Lock(ctx, uuid.NewV7()) })
	if err := roles.Lock(t.Context(), support.ID); !errors.Is(err, uow.ErrNoUnitOfWork) {
		t.Errorf("a lock that nothing would hold returned %v, want %v", err, uow.ErrNoUnitOfWork)
	}
	for _, unknown := range []struct {
		err  error
		code string
	}{{roleErr, shared.CodeRoleNotFound}, {lockErr, shared.CodeRoleNotFound}, {userErr, shared.CodeUserNotFound}} {
		if failure, ok := errors.AsType[*apperror.Error](unknown.err); !ok || failure.Code() != unknown.code {
			t.Errorf("an unknown id fails with %v, want %s", unknown.err, unknown.code)
		}
	}
}

func TestOneQueryFindsSeveralUsers(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	ada := h.signInAccount(t, contracts.CreateOrUpdateUserDto{Subject: "ada", Name: "Ada", Email: "ada@example.com"})
	bob, carol := h.signIn(t, "Bob"), h.signIn(t, "Carol")
	var queries queryCounter
	counted, err := identity.New(identity.Config{
		DB: queries.watch(t, h.db), UnitOfWork: h.uow, Checker: h.Checker, Now: time.Now,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	found, err := counted.UserIntegration().GetLookup(t.Context(), []uuid.UUID{carol.ID, ada.ID, bob.ID, ada.ID})
	if err != nil {
		t.Fatalf("GetLookup: %v", err)
	}
	if queries.count != 1 {
		t.Errorf("%d queries were made, want 1", queries.count)
	}
	want := []contracts.UserLookupDto{{ID: ada.ID, Name: "Ada", Email: "ada@example.com"}, {ID: bob.ID, Name: "Bob"}, {ID: carol.ID, Name: "Carol"}}
	slices.SortFunc(found, func(a, b contracts.UserLookupDto) int { return strings.Compare(a.Name, b.Name) })
	if diff := cmp.Diff(want, found); diff != "" {
		t.Errorf("the users (-want +got):\n%s", diff)
	}

	if none, err := h.identity.UserIntegration().GetLookup(t.Context(), nil); err != nil || len(none) != 0 {
		t.Errorf("no id gives %+v, %v", none, err)
	}
	_, err = h.identity.UserIntegration().GetLookup(t.Context(), []uuid.UUID{ada.ID, uuid.NewV7()})
	if failure, ok := errors.AsType[*apperror.Error](err); !ok || failure.Code() != shared.CodeUserNotFound {
		t.Errorf("an unknown id fails with %v, want %s", err, shared.CodeUserNotFound)
	}
}

// A queryCounter counts the queries made on the database that watch returns.
type queryCounter struct{ count int }

// watch opens the database of db again.
func (c *queryCounter) watch(t *testing.T, db *sql.DB) *sql.DB {
	t.Helper()
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatalf("Conn: %v", err)
	}
	var config *pgx.ConnConfig
	err = conn.Raw(func(driver any) error {
		pgxConn, ok := driver.(*stdlib.Conn)
		if !ok {
			return fmt.Errorf("the driver is a %T", driver)
		}
		config = pgxConn.Conn().Config()
		return nil
	})
	if err := errors.Join(err, conn.Close()); err != nil {
		t.Fatalf("read the address of the database: %v", err)
	}
	config.Tracer = c
	watched := stdlib.OpenDB(*config)
	t.Cleanup(func() {
		if err := watched.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return watched
}

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.count++
	return ctx
}

func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestALockedRoleStaysUntilTheUnitOfWorkEnds(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	admin := h.administrator(t)
	support := createRole(t, admin, "Support")
	deleted := make(chan int, 1)
	remove := func() { deleted <- admin.Do(t, http.MethodDelete, rolePath(support.ID), nil).Status }
	err := h.uow.Do(t.Context(), func(ctx context.Context) error {
		if err := h.identity.RoleIntegration().Lock(ctx, support.ID); err != nil {
			return err
		}
		go remove()
		select {
		case status := <-deleted:
			t.Errorf("the deletion of a locked role answered %d at once", status)
			deleted <- status
		case <-time.After(300 * time.Millisecond):
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if status := <-deleted; status != http.StatusNoContent {
		t.Errorf("the deletion answered %d, want 204", status)
	}
}
