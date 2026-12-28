// Package contracts holds what account offers to its HTTP layer: signing a user in,
// and telling who the current user is. Other modules read the current user from the
// context, with cairn/security.
package contracts

import (
	"context"
	"uuid"
)

// AccountAppService signs users in.
type AccountAppService interface {
	// SignIn makes the local user follow their account at the identity provider, and
	// gives the role admin to the first administrator at their first sign-in. It
	// refuses an account whose email is not verified. It is open to anonymous
	// callers, and believes its input: only the callback of the identity provider
	// calls it, with what that provider has just answered.
	SignIn(ctx context.Context, input SignInDto) (SignedInUserDto, error)
}

// CurrentUserAppService tells who the current user is.
type CurrentUserAppService interface {
	// Get returns the current user, with the permissions they effectively have. It
	// requires a signed-in user, and no permission.
	Get(ctx context.Context) (CurrentUserDto, error)
}

// SignInDto is what the identity provider says of an account.
type SignInDto struct {
	// Subject identifies the account: it is the sub claim, which never changes.
	Subject string
	// Name may be empty: the user then gets UserName as their name, or their email.
	Name     string
	UserName string
	// Email is empty when the account has none.
	Email         string
	EmailVerified bool
}

// SignedInUserDto is the user who follows the account.
type SignedInUserDto struct {
	ID    uuid.UUID
	Name  string
	Email string
}

// CurrentUserDto is the current user, as they see themselves.
type CurrentUserDto struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Email       string    `json:"email" doc:"Empty when the account has none"`
	Permissions []string  `json:"permissions" nullable:"false" doc:"Names of the permissions that the user effectively has"`
}
