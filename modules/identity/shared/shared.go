// Package shared holds what every layer of identity, and the other modules, may
// use: limits, the name of the static role, error codes and events.
package shared

import "uuid"

// The limits of the texts, in characters.
const (
	MaxRoleNameLength = 256
	MaxUserNameLength = 256
	MaxEmailLength    = 256
	// MaxSubjectLength is OpenID Connect's limit of a sub claim.
	MaxSubjectLength = 255
)

// AdminRoleName is the name of the static role that identity seeds. Who holds it
// may assign every role.
const AdminRoleName = "admin"

// The codes of the module's errors.
const (
	CodeRoleNotFound  = "Identity:RoleNotFound"
	CodeRoleNameTaken = "Identity:RoleNameTaken"
	// CodeStaticRoleRenaming and CodeStaticRoleDeletion protect the role admin.
	CodeStaticRoleRenaming = "Identity:StaticRoleRenaming"
	CodeStaticRoleDeletion = "Identity:StaticRoleDeletion"
	CodeUserNotFound       = "Identity:UserNotFound"
	// CodeRoleNotHeld is for a user who gives or removes a role that they do not
	// hold themselves.
	CodeRoleNotHeld = "Identity:RoleNotHeld"
	// CodeUserRolesChanged is for a change made from roles that the user no longer
	// has as they were read.
	CodeUserRolesChanged = "Identity:UserRolesChanged"
)

// RoleDeleted is raised when a role is deleted. Nobody holds it any more. What
// another module keeps about the role goes in the same transaction.
type RoleDeleted struct {
	ID uuid.UUID
}
