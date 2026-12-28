/** The module's permissions, from its `contracts` layer. */
export const permissions = {
  users: "Identity.Users",
  manageUserRoles: "Identity.Users.ManageRoles",
  roles: "Identity.Roles",
  createRole: "Identity.Roles.Create",
  updateRole: "Identity.Roles.Update",
  deleteRole: "Identity.Roles.Delete",
} as const;
