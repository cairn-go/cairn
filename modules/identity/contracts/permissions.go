package contracts

import "github.com/cairn-go/cairn/authorization"

// The permissions of the module.
const (
	PermissionUsers            = "Identity.Users"
	PermissionUsersManageRoles = "Identity.Users.ManageRoles"
	PermissionRoles            = "Identity.Roles"
	PermissionRolesCreate      = "Identity.Roles.Create"
	PermissionRolesUpdate      = "Identity.Roles.Update"
	PermissionRolesDelete      = "Identity.Roles.Delete"
)

// Permissions defines them, for the host.
func Permissions() []authorization.PermissionGroup {
	return []authorization.PermissionGroup{{
		Name: "Identity",
		Permissions: []authorization.Permission{
			{Name: PermissionUsers, Children: []authorization.Permission{
				{Name: PermissionUsersManageRoles},
			}},
			{Name: PermissionRoles, Children: []authorization.Permission{
				{Name: PermissionRolesCreate},
				{Name: PermissionRolesUpdate},
				{Name: PermissionRolesDelete},
			}},
		},
	}}
}
