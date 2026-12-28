// Package shared holds what every layer of permission-management, and the other
// modules, may use: who can be granted a permission, limits and error codes.
package shared

// The names of the providers, ABP's word for what permissions are granted to. The
// provider key is the id of the role or of the user.
const (
	ProviderRole = "R"
	ProviderUser = "U"
)

// MaxProviderNameLength is the limit of a provider's name, in characters.
const MaxProviderNameLength = 1

// MaxPermissionNameLength is the limit of a permission's name, in characters.
const MaxPermissionNameLength = 128

// The codes of the module's errors.
const (
	// CodeUnknownProvider is for a provider that is neither a role nor a user.
	CodeUnknownProvider = "PermissionManagement:UnknownProvider"
	// CodeUnknownPermission is for a permission that no module defines.
	CodeUnknownPermission = "PermissionManagement:UnknownPermission"
	// CodePermissionNotHeld is for a user who grants or revokes a permission that
	// they do not hold themselves.
	CodePermissionNotHeld = "PermissionManagement:PermissionNotHeld"
	// CodeGrantsChanged is for a change made from grants that are no longer as they
	// were read.
	CodeGrantsChanged = "PermissionManagement:GrantsChanged"
)
