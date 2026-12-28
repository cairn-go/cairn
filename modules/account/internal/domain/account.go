// Package domain holds the rules about the accounts that sign in. The module stores
// nothing: the users are identity's.
package domain

import (
	"cmp"
	"strings"
	"unicode/utf8"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/modules/account/shared"
	identity "github.com/cairn-go/cairn/modules/identity/shared"
	"github.com/cairn-go/cairn/validation"
)

// An Account is an account of the identity provider that may sign in here.
type Account struct {
	subject string
	name    string
	email   string
}

// NewAccount refuses an account whose email is not verified: whoever holds it could
// pass for the owner of that email. An account without an email is accepted. The name
// falls back on the user name, the email and the subject, and is cut at the length
// that a user's may have.
func NewAccount(subject, name, userName, email string, emailVerified bool) (Account, error) {
	email = strings.TrimSpace(email)
	if email != "" && !emailVerified {
		return Account{}, apperror.New(apperror.Forbidden, shared.CodeEmailNotVerified, "the email of the account is not verified")
	}
	name = cmp.Or(strings.TrimSpace(name), strings.TrimSpace(userName), email, subject)
	return Account{subject: subject, name: cut(name, identity.MaxUserNameLength), email: email}, nil
}

// Subject identifies the account at the identity provider.
func (a Account) Subject() string { return a.subject }

// Name is never empty.
func (a Account) Name() string { return a.name }

// Email is empty when the account has none.
func (a Account) Email() string { return a.email }

// A FirstAdministrator is the account appointed administrator at its first sign-in,
// known by its email. The zero value is nobody.
type FirstAdministrator struct {
	email string
}

// NewFirstAdministrator returns who has this email, nobody when it is empty.
func NewFirstAdministrator(email string) (FirstAdministrator, error) {
	if email == "" {
		return FirstAdministrator{}, nil
	}
	email, err := validation.Email(email, "firstAdminEmail", identity.MaxEmailLength)
	return FirstAdministrator{email: email}, err
}

// Is tells whether it is this account, whatever the case of its email.
func (f FirstAdministrator) Is(account Account) bool {
	return f.email != "" && strings.EqualFold(account.email, f.email)
}

// cut returns the first characters of text, without a space at the end.
func cut(text string, length int) string {
	if utf8.RuneCountInString(text) <= length {
		return text
	}
	return strings.TrimSpace(string([]rune(text)[:length]))
}
