import type { ErrorMessages } from "@cairn-go/client";

/** The module's error codes, from its `shared` layer, and those of identity that it answers. */
export const errorMessages: ErrorMessages = {
  "Identity:RoleNotFound": "This role no longer exists.",
  "Identity:UserNotFound": "This user no longer exists.",
  "PermissionManagement:GrantsChanged":
    "Someone changed these permissions meanwhile. Close this window and open it again.",
  "PermissionManagement:PermissionNotHeld":
    "You can only grant or revoke permissions that you have yourself.",
  "PermissionManagement:UnknownPermission":
    "One of these permissions no longer exists. Close this window and open it again.",
  "PermissionManagement:UnknownProvider": "Permissions are granted to a role or to a user.",
};
