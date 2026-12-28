import { rootRoute, type UiModule } from "@cairn-go/module";
import { createMemoryHistory, createRoute } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import { userEvent } from "@testing-library/user-event";
import { BookOpen, Users } from "lucide-react";
import { afterEach, expect, test, vi } from "vitest";
import { createApp } from "./index.ts";

const pages: UiModule = {
  routes: ["/users", "/books", "/books/new"].map((path) =>
    createRoute({ getParentRoute: () => rootRoute, path, component: () => <h1>{path}</h1> }),
  ),
  menu: [
    { label: "Books", icon: BookOpen, to: "/books", badge: () => <span>3 new</span> },
    { label: "Users", icon: Users, to: "/users", group: "Admin" },
  ],
};
const app = { title: "Shop", icon: "/icon.svg", modules: [pages] };

function open(path: string) {
  const history = createMemoryHistory({ initialEntries: [path] });
  const user = { id: "1", name: "Ada", email: "", permissions: [] };
  return render(createApp(app, user, history));
}

function sidebar() {
  return document.querySelector('[data-slot="sidebar"]');
}

afterEach(() => {
  document.cookie = "sidebar_state=; path=/; max-age=0";
  vi.restoreAllMocks();
});

test("the sidebar marks the entry of the page, and of those under it", async () => {
  open("/books/new");

  expect(await screen.findByRole("link", { name: "Books" })).toHaveAttribute("data-active", "true");
  expect(screen.getByRole("link", { name: "Users" })).toHaveAttribute("data-active", "false");
});

test("the entries of a group are under its title, and a badge is beside its entry", async () => {
  open("/books");

  const admin = within(await screen.findByRole("list", { name: "Admin" }));
  expect(admin.getAllByRole("link").map((link) => link.textContent)).toEqual(["Users"]);
  const books = screen.getByRole("link", { name: "Books" }).closest("li");
  expect(books).toHaveTextContent("3 new");
});

test("the sidebar is reduced to its icons and back, by its button or Ctrl+B", async () => {
  open("/users");
  const header = within(await screen.findByRole("banner"));
  expect(sidebar()).toHaveAttribute("data-state", "expanded");

  await userEvent.click(header.getByRole("button", { name: "Toggle Sidebar" }));
  expect(sidebar()).toHaveAttribute("data-collapsible", "icon");

  await userEvent.keyboard("{Control>}b{/Control}");
  expect(sidebar()).toHaveAttribute("data-state", "expanded");
});

test("the sidebar stays reduced at the next visit", async () => {
  const { unmount } = open("/users");
  await screen.findByRole("heading", { name: "/users" });
  await userEvent.keyboard("{Control>}b{/Control}");
  unmount();

  open("/users");
  await screen.findByRole("heading", { name: "/users" });

  expect(sidebar()).toHaveAttribute("data-state", "collapsed");
});

test.each([
  ["Books", "/books"],
  ["Shop", "/books"],
])("on a phone, the sidebar opens over the page, and its link %s closes it", async (name, path) => {
  const media = Object.assign(window.matchMedia(""), { matches: true });
  vi.spyOn(window, "matchMedia").mockReturnValue(media);
  open("/users");
  await screen.findByRole("heading", { name: "/users" });
  expect(screen.queryByRole("link", { name })).not.toBeInTheDocument();

  await userEvent.click(screen.getByRole("button", { name: "Toggle Sidebar" }));
  const panel = await screen.findByRole("dialog");
  await userEvent.click(within(panel).getByRole("link", { name }));

  expect(await screen.findByRole("heading", { name: path })).toBeInTheDocument();
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});
