// Package security carries the current user in the context, from the request to
// the application services.
package security

import (
	"context"
	"uuid"

	"github.com/cairn-go/cairn/apperror"
)

// CodeUnauthenticated is the code of the error of [RequireUser].
const CodeUnauthenticated = "Security:Unauthenticated"

// User is who makes a request. One without an ID is anonymous.
type User struct {
	ID    uuid.UUID
	Name  string
	Email string
}

type userKey struct{}

// WithUser returns a context whose current user is user, nobody for the zero
// User. The user of ctx itself does not change.
func WithUser(ctx context.Context, user User) context.Context {
	return context.WithValue(ctx, userKey{}, user)
}

// CurrentUser returns the user of ctx, and false when the caller is anonymous.
func CurrentUser(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(userKey{}).(User)
	if !ok || user.ID == uuid.Nil() {
		return User{}, false
	}
	return user, true
}

// RequireUser returns the user of ctx, or an unauthenticated application error
// when the caller is anonymous.
func RequireUser(ctx context.Context) (User, error) {
	user, ok := CurrentUser(ctx)
	if !ok {
		return User{}, apperror.New(apperror.Unauthenticated, CodeUnauthenticated, "sign in to do this")
	}
	return user, nil
}
