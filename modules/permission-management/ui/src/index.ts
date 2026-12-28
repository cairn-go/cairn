import type { MenuEntry } from "@cairn-go/module";
import type { AnyRoute } from "@tanstack/react-router";
import { KeyRound } from "lucide-react";
import { PermissionsButton } from "./internal/components/permissions-button.tsx";
import {
  RolePermissionsDialog,
  UserPermissionsDialog,
} from "./internal/components/permissions-dialog.tsx";
import { permissions } from "./internal/permissions.ts";
import { permissionsRoute } from "./internal/routes.ts";

/** The button of a row, and the dialog that it opens, which the page shows out of the list. */
export const rolePermissions = { Button: PermissionsButton, Dialog: RolePermissionsDialog };

/** The same for a user. */
export const userPermissions = { Button: PermissionsButton, Dialog: UserPermissionsDialog };

/** What the API asks of who opens them. */
export const grantPermission = permissions.grant;

export const routes: readonly AnyRoute[] = [permissionsRoute];

export const menu: MenuEntry[] = [
  {
    label: "Permissions",
    icon: KeyRound,
    to: "/admin/permissions",
    group: "Admin",
    permission: permissions.grant,
  },
];
