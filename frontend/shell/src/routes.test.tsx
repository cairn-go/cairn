import { requirePermission, rootRoute, type UiModule } from "@cairn-go/module";
import { createMemoryHistory, createRoute } from "@tanstack/react-router";
import { render, screen, within } from "@testing-library/react";
import { BookOpen, ShieldCheck, Users } from "lucide-react";
import { expect, test } from "vitest";
import { createApp } from "./index.ts";

function page(path: string, permission?: string) {
  return createRoute({
    getParentRoute: () => rootRoute,
    path,
    component: () => <h1>{path}</h1>,
    ...(permission !== undefined && { beforeLoad: requirePermission(permission) }),
  });
}

const catalogue: UiModule = {
  routes: ["/libraries", "/libraries/$libraryId/loans", "/libraries/$libraryId/loans/$loanId"].map(
    (path) => page(path),
  ),
  menu: [
    { label: "Libraries", icon: BookOpen, to: "/libraries" },
    { label: "Loans", icon: BookOpen, to: "/libraries/$libraryId/loans" },
  ],
};
const administration: UiModule = {
  routes: [
    page("/users", "Identity.Users"),
    page("/users/$userId", "Identity.Users"),
    page("/roles", "Identity.Roles"),
  ],
  menu: [
    { label: "Users", icon: Users, to: "/users", permission: "Identity.Users" },
    { label: "Roles", icon: ShieldCheck, to: "/roles", permission: "Identity.Roles" },
  ],
};

function open(path: string, modules: readonly UiModule[], permissions: readonly string[] = []) {
  const history = createMemoryHistory({ initialEntries: [path] });
  const user = { id: "1", name: "Ada", email: "", permissions: [...permissions] };
  render(createApp({ title: "Shop", icon: "/icon.svg", modules }, user, history));
  return history;
}

/** The entries of the menu, in their order, with their addresses. */
async function entries() {
  const menu = within(await screen.findByRole("navigation", { name: "Main" }));
  return menu.queryAllByRole("link").map((link) => [link.textContent, link.getAttribute("href")]);
}

test("the pages of every module show in the same frame", async () => {
  const history = open("/libraries", [catalogue, administration], ["Identity.Roles"]);
  expect(await screen.findByRole("heading", { name: "/libraries" })).toBeInTheDocument();

  history.push("/roles");
  expect(await screen.findByRole("heading", { name: "/roles" })).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Shop" })).toHaveAttribute("href", "/");
  expect(screen.getByRole("button", { name: "Ada" })).toBeInTheDocument();
});

test("the menu shows what the user may open, in the order of the modules", async () => {
  open("/users", [catalogue, administration], ["Identity.Users"]);

  expect(await entries()).toEqual([
    ["Libraries", "/libraries"],
    ["Users", "/users"],
  ]);
});

test("the menu of an object shows on its pages, with its address", async () => {
  const history = open("/libraries/north%20wing/loans", [catalogue]);
  const ofTheLibrary = [["Loans", "/libraries/north%20wing/loans"]];
  expect(await entries()).toEqual(ofTheLibrary);

  history.push("/libraries/north%20wing/loans/7");
  await screen.findByRole("heading", { name: "/libraries/$libraryId/loans/$loanId" });
  expect(await entries()).toEqual(ofTheLibrary);
});

test("a page about something that has no menu keeps the one above", async () => {
  open("/users/7", [catalogue, administration], ["Identity.Users"]);

  expect(await entries()).toEqual([
    ["Libraries", "/libraries"],
    ["Users", "/users"],
  ]);
});

test("the home page leads to the first entry of the user's menu", async () => {
  const history = open("/", [administration, catalogue], ["Identity.Roles"]);

  expect(await screen.findByRole("heading", { name: "/roles" })).toBeInTheDocument();
  expect(history.location.pathname).toBe("/roles");
});

test("a user with an empty menu is told so", async () => {
  open("/", [administration]);

  expect(await screen.findByText("There is nothing here for you yet.")).toBeInTheDocument();
});

test.each([
  ["an unknown address", "/nowhere"],
  ["a page that the user may not open", "/roles"],
])("%s says that it does not exist, in the frame", async (_, path) => {
  open(path, [administration], ["Identity.Users"]);

  expect(await screen.findByRole("heading", { name: "This page does not exist." })).toBeVisible();
  expect(screen.getByRole("link", { name: "Users" })).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Back to the start" })).toHaveAttribute("href", "/");
});
