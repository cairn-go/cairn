package domain

import (
	"context"
	"slices"
	"uuid"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/modules/identity/shared"
	"github.com/cairn-go/cairn/validation"
)

// A User is an aggregate root: the local copy of an account of the identity
// provider, with the roles it has here.
type User struct {
	ddd.Audit

	id      uuid.UUID
	subject string
	name    string
	email   string
	roleIDs []uuid.UUID
	// storedRoleIDs are the roles that the repository has.
	storedRoleIDs []uuid.UUID
}

// NewUser returns the user of an account, without roles.
func NewUser(id uuid.UUID, subject, name, email string) (*User, error) {
	subject, err := validation.Required(subject, "subject", shared.MaxSubjectLength)
	if err != nil {
		return nil, err
	}
	user := &User{id: id, subject: subject}
	if _, err := user.UpdateProfile(name, email); err != nil {
		return nil, err
	}
	return user, nil
}

// RestoreUser rebuilds a stored user.
func RestoreUser(id uuid.UUID, subject, name, email string, roleIDs []uuid.UUID, audit ddd.Audit) *User {
	return &User{Audit: audit, id: id, subject: subject, name: name, email: email, roleIDs: roleIDs, storedRoleIDs: slices.Clone(roleIDs)}
}

// ID identifies the user here.
func (u *User) ID() uuid.UUID { return u.id }

// Subject identifies the account at the identity provider. It never changes.
func (u *User) Subject() string { return u.subject }

// Name is the display name of the account. Several users may have the same.
func (u *User) Name() string { return u.name }

// Email is empty when the account has none.
func (u *User) Email() string { return u.email }

// RoleIDs are the user's roles, in no particular order.
func (u *User) RoleIDs() []uuid.UUID { return slices.Clone(u.roleIDs) }

// HasRole tells whether the user has a role.
func (u *User) HasRole(id uuid.UUID) bool { return slices.Contains(u.roleIDs, id) }

// UpdateProfile takes the name and the email that the account has now, and tells
// whether one of them changed.
func (u *User) UpdateProfile(name, email string) (changed bool, err error) {
	name, err = validation.Required(name, "name", shared.MaxUserNameLength)
	if err != nil {
		return false, err
	}
	if email != "" {
		if email, err = validation.Email(email, "email", shared.MaxEmailLength); err != nil {
			return false, err
		}
	}
	changed = name != u.name || email != u.email
	u.name, u.email = name, email
	return changed, nil
}

// MayAssign tells whether the user may give a role to someone, or remove it: they
// hold it, or they hold the role admin.
func (u *User) MayAssign(roleID, adminRoleID uuid.UUID) bool {
	return u.HasRole(roleID) || u.HasRole(adminRoleID)
}

// ConfirmRoles fails with a conflict when the user no longer has the roles that
// someone read before changing them.
func (u *User) ConfirmRoles(read []uuid.UUID) error {
	if len(without(u.roleIDs, read)) > 0 || len(without(read, u.roleIDs)) > 0 {
		return apperror.New(apperror.Conflict, shared.CodeUserRolesChanged, "the roles of the user have changed meanwhile")
	}
	return nil
}

// ChangeRoles replaces the user's roles, on behalf of the user by. It refuses to
// give or remove a role that by may not assign.
func (u *User) ChangeRoles(roleIDs []uuid.UUID, by *User, adminRoleID uuid.UUID) error {
	var wanted []uuid.UUID
	for _, id := range roleIDs {
		if !slices.Contains(wanted, id) {
			wanted = append(wanted, id)
		}
	}
	for _, id := range slices.Concat(wanted, u.roleIDs) {
		if changes := u.HasRole(id) != slices.Contains(wanted, id); changes && !by.MayAssign(id, adminRoleID) {
			return apperror.New(apperror.Forbidden, shared.CodeRoleNotHeld, "only a user who has a role may give or remove it").
				With("roleId", id)
		}
	}
	u.roleIDs = wanted
	return nil
}

// AppointAdministrator gives the user the role admin on behalf of the application,
// when nobody could.
func (u *User) AppointAdministrator(adminRoleID uuid.UUID) {
	if !u.HasRole(adminRoleID) {
		u.roleIDs = append(u.roleIDs, adminRoleID)
	}
}

// TakeRoleChanges returns the roles given and removed since the user was loaded,
// or since the last call. The repository saves only these: a role that was
// deleted meanwhile must not come back with the others.
func (u *User) TakeRoleChanges() (added, removed []uuid.UUID) {
	added, removed = without(u.roleIDs, u.storedRoleIDs), without(u.storedRoleIDs, u.roleIDs)
	u.storedRoleIDs = slices.Clone(u.roleIDs)
	return added, removed
}

// without returns the ids that are not among others.
func without(ids, others []uuid.UUID) []uuid.UUID {
	return slices.DeleteFunc(slices.Clone(ids), func(id uuid.UUID) bool { return slices.Contains(others, id) })
}

// A UserLookup is what other modules show of a user. It is only read.
type UserLookup struct {
	ID    uuid.UUID
	Name  string
	Email string
}

// UserRepository stores users. Whoever changes a user first reads it with a method
// that locks it, so that a sign-in and a change of roles do not undo each other.
type UserRepository interface {
	// Get fails with a not found application error.
	Get(ctx context.Context, id uuid.UUID) (*User, error)
	// Find tells whether there is such a user: absence is a normal answer.
	Find(ctx context.Context, id uuid.UUID) (*User, bool, error)
	// Lock is Get, and no other unit of work changes the user until this one ends.
	Lock(ctx context.Context, id uuid.UUID) (*User, error)
	// LockSubject finds the user of an account. Until the unit of work ends, no
	// other one creates or changes it, even if there is none yet.
	LockSubject(ctx context.Context, subject string) (*User, bool, error)
	// GetList returns one page of the users whose name or email contains filter,
	// whatever its case, and how many there are in all. They have their roles. By
	// default they are sorted by name.
	GetList(ctx context.Context, filter, sorting string, skipCount, maxResultCount int) ([]*User, int64, error)
	// GetLookup returns the users with these ids, in no particular order. It fails with
	// a not found application error when one of them does not exist.
	GetLookup(ctx context.Context, ids []uuid.UUID) ([]UserLookup, error)
	Insert(ctx context.Context, user *User) error
	// Update saves the user, and of their roles only what changed.
	Update(ctx context.Context, user *User) error
	// RemoveRole takes a deleted role from every user.
	RemoveRole(ctx context.Context, roleID uuid.UUID) error
}
