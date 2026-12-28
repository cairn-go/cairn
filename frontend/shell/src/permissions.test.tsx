import * as identity from "@cairn-go/identity";
import * as permissionManagement from "@cairn-go/permission-management";
import { server } from "@cairn-go/testkit";
import { createMemoryHistory } from "@tanstack/react-router";
import { render, screen } from "@testing-library/react";
import { userEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, expect, test } from "vitest";
import { createApp } from "./index.ts";

// The real pages of identity and of permission-management, which do not know each other.

beforeEach(() => {
  server.use(
    http.get("*/api/identity/users", () =>
      HttpResponse.json({
        items: [{ id: "7", name: "Grace", email: "grace@example.com", roles: [] }],
        totalCount: 1,
      }),
    ),
    http.get("*/api/identity/roles", () =>
      HttpResponse.json({ items: [{ id: "8", name: "Editor", isStatic: false }] }),
    ),
    http.get("*/api/permission-management/permissions", () =>
      HttpResponse.json({ entityDisplayName: "", groups: [] }),
    ),
  );
});

function open(path: string, permissions: string[]) {
  const history = createMemoryHistory({ initialEntries: [path] });
  const user = { id: "1", name: "Ada", email: "", permissions };
  const modules = [identity, permissionManagement];
  render(createApp({ title: "Shop", icon: "/icon.svg", modules }, user, history));
}

test.each([
  ["a user", "/admin/users", "Identity.Users", "Grace"],
  ["a role", "/admin/roles", "Identity.Roles", "Editor"],
])(
  "who may grant permissions opens those of %s from its row",
  async (_, path, permission, name) => {
    open(path, [permission, "PermissionManagement.Grant"]);

    await userEvent.click(await screen.findByRole("button", { name: `Permissions of ${name}` }));

    expect(await screen.findByRole("dialog", { name: new RegExp(name) })).toBeInTheDocument();
  },
);

test("who may not grant permissions is not offered to", async () => {
  open("/admin/users", ["Identity.Users"]);

  expect(await screen.findByText("Grace")).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Permissions of Grace" })).not.toBeInTheDocument();
});
