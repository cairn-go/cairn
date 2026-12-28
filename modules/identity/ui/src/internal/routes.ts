import { requirePermission, rootRoute } from "@cairn-go/module";
import { createRoute } from "@tanstack/react-router";
import { RolesPage } from "./pages/roles-page.tsx";
import { UsersPage } from "./pages/users-page.tsx";
import { permissions } from "./permissions.ts";

export const usersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/admin/users",
  beforeLoad: requirePermission(permissions.users),
  component: UsersPage,
});

export const rolesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/admin/roles",
  beforeLoad: requirePermission(permissions.roles),
  component: RolesPage,
});
