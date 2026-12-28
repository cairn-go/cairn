package authorization

import (
	"errors"
	"fmt"
	"slices"
)

// A Registry holds the permission definitions of every module of a host. The
// host adds them while it wires its modules, before it seeds and serves: adding
// is not safe while another goroutine reads.
//
//	registry := authorization.NewRegistry()
//	for _, m := range app.Modules() {
//		err := registry.Add(m.Permissions...)
//	}
type Registry struct {
	groups      []PermissionGroup
	permissions map[string]definition
}

// A definition is a permission with the name of its parent, empty at the top of
// its group.
type definition struct {
	permission Permission
	parent     string
}

// NewRegistry returns a registry without any definition.
func NewRegistry() *Registry {
	return &Registry{permissions: make(map[string]definition)}
}

// Add adds the groups of a module. It fails when a group or a permission has no
// name, or a name already taken: the host cannot start then.
func (r *Registry) Add(groups ...PermissionGroup) error {
	for _, group := range groups {
		if group.Name == "" {
			return errors.New("a permission group has no name")
		}
		if slices.ContainsFunc(r.groups, func(g PermissionGroup) bool { return g.Name == group.Name }) {
			return fmt.Errorf("two permission groups are named %s", group.Name)
		}
		if err := r.addPermissions(group.Permissions, ""); err != nil {
			return fmt.Errorf("permission group %s: %w", group.Name, err)
		}
		r.groups = append(r.groups, group)
	}
	return nil
}

func (r *Registry) addPermissions(permissions []Permission, parent string) error {
	for _, permission := range permissions {
		if permission.Name == "" {
			return errors.New("a permission has no name")
		}
		if _, taken := r.permissions[permission.Name]; taken {
			return fmt.Errorf("two permissions are named %s", permission.Name)
		}
		r.permissions[permission.Name] = definition{permission: permission, parent: parent}
		if err := r.addPermissions(permission.Children, permission.Name); err != nil {
			return err
		}
	}
	return nil
}

// Groups returns the definitions in the order they were added. The caller must
// not modify the permissions they hold.
func (r *Registry) Groups() []PermissionGroup {
	return slices.Clone(r.groups)
}

// IsDefined tells whether a module defines a permission of this name.
func (r *Registry) IsDefined(name string) bool {
	_, defined := r.permissions[name]
	return defined
}

// IsEffective tells whether a user holds a permission, from what granted says
// of each name: the permission is defined, and it and all its ancestors are
// granted. The grants of a user are theirs and those of their roles, combined.
func (r *Registry) IsEffective(name string, granted func(name string) bool) bool {
	if !r.IsDefined(name) || !granted(name) {
		return false
	}
	for _, ancestor := range r.Ancestors(name) {
		if !granted(ancestor) {
			return false
		}
	}
	return true
}

// Ancestors returns the parent of a permission, then the parent's parent and so
// on. There are none for an undefined permission.
func (r *Registry) Ancestors(name string) []string {
	var ancestors []string
	for parent := r.permissions[name].parent; parent != ""; parent = r.permissions[parent].parent {
		ancestors = append(ancestors, parent)
	}
	return ancestors
}

// Descendants returns the children of a permission, each followed by its own
// descendants. There are none for an undefined permission.
func (r *Registry) Descendants(name string) []string {
	var descendants []string
	for _, child := range r.permissions[name].permission.Children {
		descendants = append(descendants, child.Name)
		descendants = append(descendants, r.Descendants(child.Name)...)
	}
	return descendants
}
