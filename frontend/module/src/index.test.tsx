import { renderRoutes } from "@cairn-go/testkit";
import { createRoute } from "@tanstack/react-router";
import { screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { requirePermission, rootRoute, usePermission } from "./index.ts";

function Roles() {
  return usePermission("Identity.Roles.Create") ? <button>New role</button> : <p>Read only</p>;
}
const rolesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/roles",
  component: Roles,
});

test("a page shows what the user's permissions allow", async () => {
  renderRoutes([rolesRoute], "/roles", { permissions: ["Identity.Roles.Create"] });

  expect(await screen.findByRole("button", { name: "New role" })).toBeInTheDocument();
});

test("a page hides what the user's permissions do not allow", async () => {
  renderRoutes([rolesRoute], "/roles", { permissions: ["Identity.Roles"] });

  expect(await screen.findByText("Read only")).toBeInTheDocument();
});

test("a page that requires a permission does not exist for who lacks it", async () => {
  const hiddenRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/hidden",
    beforeLoad: requirePermission("Identity.Users"),
    component: () => <h1>Users</h1>,
  });

  const { unmount } = renderRoutes([hiddenRoute], "/hidden", { permissions: ["Identity.Roles"] });
  expect(await screen.findByText("Not Found")).toBeInTheDocument();
  unmount();

  renderRoutes([hiddenRoute], "/hidden", { permissions: ["Identity.Users"] });
  expect(await screen.findByRole("heading", { name: "Users" })).toBeInTheDocument();
});
