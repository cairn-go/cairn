package security_test

import (
	"errors"
	"net/http"
	"testing"
	"uuid"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/security"
)

var (
	bob = security.User{ID: uuid.MustParse("0198c5a2-0000-7000-8000-000000000001"), Name: "Bob", Email: "bob@example.com"}
	lee = security.User{ID: uuid.MustParse("0198c5a2-0000-7000-8000-000000000002"), Name: "Lee", Email: "lee@example.com"}
)

func TestTheCurrentUserIsReadFromTheContext(t *testing.T) {
	ctx := security.WithUser(t.Context(), bob)

	if got, ok := security.CurrentUser(ctx); !ok || got != bob {
		t.Errorf("CurrentUser = %+v, %t, want Bob", got, ok)
	}
}

func TestAContextWithoutAUserIsAnonymous(t *testing.T) {
	if got, ok := security.CurrentUser(t.Context()); ok || got != (security.User{}) {
		t.Errorf("CurrentUser = %+v, %t, want nobody", got, ok)
	}
}

func TestAUserWithoutAnIDIsAnonymous(t *testing.T) {
	ctx := security.WithUser(t.Context(), security.User{Name: "Bob", Email: "bob@example.com"})

	if got, ok := security.CurrentUser(ctx); ok || got != (security.User{}) {
		t.Errorf("CurrentUser = %+v, %t, want nobody", got, ok)
	}
}

func TestAnotherUserHoldsOnlyInItsOwnContext(t *testing.T) {
	outer := security.WithUser(t.Context(), bob)
	inner := security.WithUser(outer, lee)
	nobody := security.WithUser(inner, security.User{})

	if got, _ := security.CurrentUser(inner); got != lee {
		t.Errorf("the inner user is %+v, want Lee", got)
	}
	if got, ok := security.CurrentUser(nobody); ok {
		t.Errorf("the innermost user is %+v, want nobody", got)
	}
	if got, _ := security.CurrentUser(outer); got != bob {
		t.Errorf("the outer user is %+v, want Bob", got)
	}
}

func TestRequireUserReturnsTheCurrentUser(t *testing.T) {
	got, err := security.RequireUser(security.WithUser(t.Context(), bob))
	if err != nil || got != bob {
		t.Errorf("RequireUser = %+v, %v, want Bob", got, err)
	}
}

func TestRequireUserRefusesAnAnonymousCaller(t *testing.T) {
	_, err := security.RequireUser(t.Context())

	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("RequireUser returned %v, want an application error", err)
	}
	if appErr.Kind() != apperror.Unauthenticated || appErr.Code() != "Security:Unauthenticated" {
		t.Errorf("got kind %q and code %q", appErr.Kind(), appErr.Code())
	}
	if got := apperror.HTTPStatus(err); got != http.StatusUnauthorized {
		t.Errorf("HTTPStatus = %d, want 401", got)
	}
}
