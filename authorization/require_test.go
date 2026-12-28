package authorization_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/security"
)

var (
	bob = security.User{ID: uuid.MustParse("0198c5a2-0000-7000-8000-000000000001"), Name: "Bob"}
	lee = security.User{ID: uuid.MustParse("0198c5a2-0000-7000-8000-000000000002"), Name: "Lee"}
)

var errStoreDown = errors.New("the store is down")

// onlyBob stands for permission-management: Bob may update books, and nobody
// can tell who may delete them.
type onlyBob struct{}

func (onlyBob) IsGranted(ctx context.Context, name string) (bool, error) {
	if name == "Library.Books.Delete" {
		// A checker that fails is refused whatever else it answers.
		return true, errStoreDown
	}
	user, _ := security.CurrentUser(ctx)
	return user == bob && name == "Library.Books.Update", nil
}

func TestRequireAcceptsAUserWhoIsGrantedThePermission(t *testing.T) {
	ctx := security.WithUser(t.Context(), bob)

	if err := authorization.Require(ctx, onlyBob{}, "Library.Books.Update"); err != nil {
		t.Errorf("Require = %v, want no error", err)
	}
}

func TestRequireRefusesAUserWhoLacksThePermission(t *testing.T) {
	ctx := security.WithUser(t.Context(), lee)

	err := authorization.Require(ctx, onlyBob{}, "Library.Books.Update")

	refusal, ok := errors.AsType[*apperror.Error](err)
	if !ok || refusal.Kind() != apperror.Forbidden || refusal.Code() != "Authorization:PermissionNotGranted" {
		t.Fatalf("Require = %v, want the forbidden error Authorization:PermissionNotGranted", err)
	}
	if diff := cmp.Diff(map[string]any{"permission": "Library.Books.Update"}, refusal.Details()); diff != "" {
		t.Errorf("details (-want +got):\n%s", diff)
	}
	if got := apperror.HTTPStatus(err); got != http.StatusForbidden {
		t.Errorf("status %d, want 403", got)
	}
}

// everything is a checker that grants every permission to anybody.
type everything struct{}

func (everything) IsGranted(context.Context, string) (bool, error) { return true, nil }

func TestRequireRefusesAnAnonymousCallerWhateverTheChecker(t *testing.T) {
	err := authorization.Require(t.Context(), everything{}, "Library.Books.Update")

	if refusal, ok := errors.AsType[*apperror.Error](err); !ok || refusal.Kind() != apperror.Unauthenticated {
		t.Errorf("Require = %v, want an unauthenticated error", err)
	}
}

func TestRequireReturnsTheErrorOfAFailingChecker(t *testing.T) {
	err := authorization.Require(security.WithUser(t.Context(), bob), onlyBob{}, "Library.Books.Delete")

	if !errors.Is(err, errStoreDown) {
		t.Fatalf("Require = %v, want the checker's error", err)
	}
	if got := apperror.HTTPStatus(err); got != http.StatusInternalServerError {
		t.Errorf("status %d, want 500: failing to check is not a refusal", got)
	}
}
