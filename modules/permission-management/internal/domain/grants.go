// Package domain holds the aggregate of permission-management, the permissions
// granted to a role or a user, with its repository.
package domain

import (
	"context"
	"slices"
	"uuid"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/modules/permission-management/shared"
	"github.com/cairn-go/cairn/validation"
)

// A Holder is who permissions are granted to: a role or a user, by id.
type Holder struct {
	providerName string
	providerKey  uuid.UUID
}

// NewHolder returns the role or the user that a provider's name and key designate.
func NewHolder(providerName string, providerKey uuid.UUID) (Holder, error) {
	if providerName != shared.ProviderRole && providerName != shared.ProviderUser {
		return Holder{}, apperror.New(apperror.Validation, shared.CodeUnknownProvider, "permissions are granted to a role or to a user")
	}
	return Holder{providerName: providerName, providerKey: providerKey}, nil
}

// Role returns the holder that is this role.
func Role(id uuid.UUID) Holder { return Holder{providerName: shared.ProviderRole, providerKey: id} }

// User returns the holder that is this user.
func User(id uuid.UUID) Holder { return Holder{providerName: shared.ProviderUser, providerKey: id} }

// ProviderName tells whether the holder is a role or a user.
func (h Holder) ProviderName() string { return h.providerName }

// ProviderKey is the id of the role or of the user.
func (h Holder) ProviderKey() uuid.UUID { return h.providerKey }

// Definitions are the permissions that the modules define.
type Definitions interface {
	IsDefined(name string) bool
	Ancestors(name string) []string
	Descendants(name string) []string
}

// A Granter is the user who grants and revokes permissions.
type Granter struct {
	// IsAdministrator is true for a holder of the role admin.
	IsAdministrator bool
	// Holds tells whether the user effectively has a permission.
	Holds func(name string) bool
}

// MayGrant tells whether the user may grant a permission, or revoke it: they hold
// it, or they hold the role admin.
func (g Granter) MayGrant(name string) bool { return g.IsAdministrator || g.Holds(name) }

// Grants is an aggregate root: the permissions granted to one holder. Every holder
// has one, empty at first. A grant may be left from a permission that is no longer
// defined: it counts for nothing, and stays.
type Grants struct {
	holder Holder
	names  []string
	// storedNames are the grants that the repository has.
	storedNames []string
}

// RestoreGrants rebuilds the stored grants of a holder.
func RestoreGrants(holder Holder, names []string) *Grants {
	return &Grants{holder: holder, names: names, storedNames: slices.Clone(names)}
}

// Holder is who the permissions are granted to.
func (g *Grants) Holder() Holder { return g.holder }

// Has tells whether a permission is granted, whatever its ancestors.
func (g *Grants) Has(name string) bool { return slices.Contains(g.names, name) }

// Confirm fails with a conflict when the grants are no longer those that someone
// read before changing them.
func (g *Grants) Confirm(read []string, definitions Definitions) error {
	granted := g.defined(definitions)
	if len(without(granted, read)) > 0 || len(without(read, granted)) > 0 {
		return apperror.New(apperror.Conflict, shared.CodeGrantsChanged, "the grants have changed meanwhile")
	}
	return nil
}

// Change replaces the grants on behalf of a user. What it adds comes with its
// ancestors, what it removes goes with its descendants, even one that it adds. It
// refuses to grant or revoke a permission that the user may not grant.
func (g *Grants) Change(wanted []string, by Granter, definitions Definitions) error {
	if slices.ContainsFunc(wanted, func(name string) bool { return !definitions.IsDefined(name) }) {
		return apperror.New(apperror.Validation, shared.CodeUnknownPermission, "a permission is not defined")
	}
	names := slices.Clone(g.names)
	for _, name := range without(wanted, g.names) {
		names = union(names, append(definitions.Ancestors(name), name))
	}
	for _, name := range without(g.defined(definitions), wanted) {
		names = without(names, append(definitions.Descendants(name), name))
	}
	for _, name := range slices.Concat(without(names, g.names), without(g.names, names)) {
		if !by.MayGrant(name) {
			return apperror.New(apperror.Forbidden, shared.CodePermissionNotHeld, "only a user who has a permission may grant or revoke it").
				With("permission", name)
		}
	}
	g.names = names
	return nil
}

// GrantAll adds permissions on behalf of the application.
func (g *Grants) GrantAll(names []string) error {
	for _, name := range names {
		if _, err := validation.Required(name, "name", shared.MaxPermissionNameLength); err != nil {
			return err
		}
	}
	g.names = union(g.names, names)
	return nil
}

// TakeChanges returns what was granted and revoked since the grants were loaded, or
// since the last call, for the repository to save.
func (g *Grants) TakeChanges() (granted, revoked []string) {
	granted, revoked = without(g.names, g.storedNames), without(g.storedNames, g.names)
	g.storedNames = slices.Clone(g.names)
	return granted, revoked
}

// defined returns the grants of permissions that still exist.
func (g *Grants) defined(definitions Definitions) []string {
	return slices.DeleteFunc(slices.Clone(g.names), func(name string) bool { return !definitions.IsDefined(name) })
}

// union returns names followed by those of others that it lacks.
func union(names, others []string) []string {
	names = slices.Clone(names)
	for _, other := range others {
		if !slices.Contains(names, other) {
			names = append(names, other)
		}
	}
	return names
}

// without returns the names that are not among others.
func without(names, others []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return slices.Contains(others, name) })
}

// GrantsRepository stores the grants of roles and users. Whoever changes them first
// reads them with Lock.
type GrantsRepository interface {
	// GetMany returns the grants of each holder, in the same order.
	GetMany(ctx context.Context, holders []Holder) ([]*Grants, error)
	// Lock returns the grants of a holder. Until the unit of work ends, no other one
	// that calls Lock changes them, even if there is none yet.
	Lock(ctx context.Context, holder Holder) (*Grants, error)
	// Update saves what changed.
	Update(ctx context.Context, grants *Grants) error
	// Delete deletes all the grants of a holder.
	Delete(ctx context.Context, holder Holder) error
}
