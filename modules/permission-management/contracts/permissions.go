package contracts

import "github.com/cairn-go/cairn/authorization"

// PermissionGrant is the permission to see, grant and revoke permissions.
const PermissionGrant = "PermissionManagement.Grant"

// Permissions defines the module's permissions, for the host.
func Permissions() []authorization.PermissionGroup {
	return []authorization.PermissionGroup{{
		Name:        "PermissionManagement",
		Permissions: []authorization.Permission{{Name: PermissionGrant}},
	}}
}
