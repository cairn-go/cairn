import type { MenuEntry } from "@cairn-go/module";
import type { AnyRoute } from "@tanstack/react-router";
import { ShieldCheck, Users } from "lucide-react";
import { permissions } from "./internal/permissions.ts";
import { rolesRoute, usersRoute } from "./internal/routes.ts";

export { IdentityPagesSlots } from "./internal/slots.ts";

export const routes: readonly AnyRoute[] = [usersRoute, rolesRoute];

export const menu: MenuEntry[] = [
  {
    label: "Users",
    icon: Users,
    to: "/admin/users",
    group: "Admin",
    permission: permissions.users,
  },
  {
    label: "Roles",
    icon: ShieldCheck,
    to: "/admin/roles",
    group: "Admin",
    permission: permissions.roles,
  },
];
