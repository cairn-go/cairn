// Package domain holds the two aggregates of identity, the role and the user, with
// their repositories.
package domain

import (
	"context"
	"strings"
	"uuid"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/modules/identity/shared"
	"github.com/cairn-go/cairn/validation"
)

// A Role is an aggregate root: a name under which permissions are granted. A
// static one can be neither renamed nor deleted.
type Role struct {
	ddd.Audit
	ddd.Events

	id       uuid.UUID
	name     string
	isStatic bool
}

// NewRole returns a role that administrators manage.
func NewRole(id uuid.UUID, name string) (*Role, error) {
	name, err := validRoleName(name)
	if err != nil {
		return nil, err
	}
	return &Role{id: id, name: name}, nil
}

// NewAdminRole returns the static role admin.
func NewAdminRole(id uuid.UUID) *Role {
	return &Role{id: id, name: shared.AdminRoleName, isStatic: true}
}

// RestoreRole rebuilds a stored role.
func RestoreRole(id uuid.UUID, name string, isStatic bool, audit ddd.Audit) *Role {
	return &Role{Audit: audit, id: id, name: name, isStatic: isStatic}
}

// ID identifies the role.
func (r *Role) ID() uuid.UUID { return r.id }

// Name is unique, whatever its case.
func (r *Role) Name() string { return r.name }

// NormalizedName is the form of the name under which it is unique.
func (r *Role) NormalizedName() string { return strings.ToUpper(r.name) }

// IsStatic tells whether the role can be neither renamed nor deleted.
func (r *Role) IsStatic() bool { return r.isStatic }

// Rename gives the role another name.
func (r *Role) Rename(name string) error {
	name, err := validRoleName(name)
	if err != nil || name == r.name {
		return err
	}
	if r.isStatic {
		return apperror.New(apperror.Business, shared.CodeStaticRoleRenaming, "a static role cannot be renamed")
	}
	r.name = name
	return nil
}

// Delete allows the deletion of the role, which its repository then does.
func (r *Role) Delete() error {
	if r.isStatic {
		return apperror.New(apperror.Business, shared.CodeStaticRoleDeletion, "a static role cannot be deleted")
	}
	r.Raise(shared.RoleDeleted{ID: r.id})
	return nil
}

func validRoleName(name string) (string, error) {
	return validation.Required(name, "name", shared.MaxRoleNameLength)
}

// RoleRepository stores roles.
type RoleRepository interface {
	// Get fails with a not found application error.
	Get(ctx context.Context, id uuid.UUID) (*Role, error)
	// Find tells whether there is such a role: absence is a normal answer.
	Find(ctx context.Context, id uuid.UUID) (*Role, bool, error)
	// FindAdmin returns the static role admin, which is missing only before the
	// first seeding.
	FindAdmin(ctx context.Context) (*Role, bool, error)
	// GetList returns every role, sorted by name.
	GetList(ctx context.Context) ([]*Role, error)
	// LockMany keeps the roles with these ids from being renamed or deleted until
	// the unit of work ends. It fails with a not found application error when one
	// is missing.
	LockMany(ctx context.Context, ids []uuid.UUID) error
	// Insert and Update fail with a conflict when another role has the name.
	Insert(ctx context.Context, role *Role) error
	Update(ctx context.Context, role *Role) error
	// Delete deletes the row. The users of the role lose it.
	Delete(ctx context.Context, role *Role) error
}
