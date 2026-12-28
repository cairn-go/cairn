import type { ErrorMessages } from "@cairn-go/client";

/** The module's error codes, from its `shared` layer. */
export const errorMessages: ErrorMessages = {
  "Identity:RoleNameTaken": "Another role already has this name.",
  "Identity:RoleNotFound": "This role no longer exists.",
  "Identity:RoleNotHeld": "You can only give or remove roles that you have yourself.",
  "Identity:StaticRoleDeletion": "This role cannot be deleted.",
  "Identity:StaticRoleRenaming": "This role cannot be renamed.",
  "Identity:UserNotFound": "This user no longer exists.",
  "Identity:UserRolesChanged":
    "Someone changed the roles of this user meanwhile. Close this window and open it again.",
};
