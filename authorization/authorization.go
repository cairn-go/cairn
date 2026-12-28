package authorization

import (
	"context"
	"fmt"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/security"
)

// CodePermissionNotGranted is the code of the error of [Require].
const CodePermissionNotGranted = "Authorization:PermissionNotGranted"

// A Checker answers for the current user of a context. The permission-management
// module implements it.
type Checker interface {
	// IsGranted tells whether the current user holds a permission, by the rule
	// of [Registry.IsEffective]. An anonymous caller holds none. An error means
	// that it could not tell.
	IsGranted(ctx context.Context, name string) (bool, error)
}

// Require returns nil when the current user holds a permission. Otherwise it
// returns a forbidden application error, or the one of [security.RequireUser]
// when the caller is anonymous.
func Require(ctx context.Context, checker Checker, name string) error {
	if _, err := security.RequireUser(ctx); err != nil {
		return err
	}
	granted, err := checker.IsGranted(ctx, name)
	if err != nil {
		return fmt.Errorf("check the permission %s: %w", name, err)
	}
	if !granted {
		return apperror.New(apperror.Forbidden, CodePermissionNotGranted, "a permission is missing to do this").
			With("permission", name)
	}
	return nil
}
