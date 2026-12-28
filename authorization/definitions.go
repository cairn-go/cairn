// Package authorization holds the permissions that modules define, and checks
// that the current user is granted one.
package authorization

// A PermissionGroup gathers the permissions of a module.
type PermissionGroup struct {
	// Name is the first part of its permissions' names, as in PermissionManagement.
	Name        string
	Permissions []Permission
}

// A Permission is something a user may be granted. A child is an action on what
// its parent gives access to.
type Permission struct {
	// Name is Module.Resource or Module.Resource.Action, unique among all modules.
	Name     string
	Children []Permission
}
