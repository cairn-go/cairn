import { requirePermission, rootRoute } from "@cairn-go/module";
import { createRoute } from "@tanstack/react-router";
import { PermissionsPage } from "./pages/permissions-page.tsx";
import { permissions } from "./permissions.ts";

export const permissionsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/admin/permissions",
  beforeLoad: requirePermission(permissions.grant),
  component: PermissionsPage,
});
