import * as account from "@cairn-go/account";
import { rootRoute, type UiModule } from "@cairn-go/module";
import { refuse, server } from "@cairn-go/testkit";
import { createRoute } from "@tanstack/react-router";
import { act, fireEvent, screen } from "@testing-library/react";
import { Users } from "lucide-react";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, expect, test } from "vitest";
import { start } from "./index.ts";

const page: UiModule = {
  routes: ["/page", "/welcome"].map((path) =>
    createRoute({ getParentRoute: () => rootRoute, path, component: () => <h1>{path}</h1> }),
  ),
  menu: [{ label: "Users", icon: Users, to: "/page", permission: "Identity.Users" }],
  publicPaths: ["/welcome"],
};
const app = { title: "Shop", icon: "/icon.svg", modules: [page, account] };

let container: HTMLElement;
let stop: (() => void) | undefined;

beforeEach(() => {
  container = document.body.appendChild(document.createElement("div"));
  container.id = "root";
});
afterEach(() => {
  act(() => stop?.());
  stop = undefined;
  container.remove();
  window.history.replaceState(null, "", "/");
});

async function open(path: string) {
  window.history.replaceState(null, "", path);
  await act(async () => {
    stop = await start(app);
  });
}

function answer(response: () => Response) {
  server.use(http.get("*/api/account/current-user", response));
}

test("shows the app to the current user, with what they may open", async () => {
  answer(() =>
    HttpResponse.json({ id: "1", name: "Ada", email: "", permissions: ["Identity.Users"] }),
  );

  await open("/page");

  expect(await screen.findByRole("heading", { name: "/page" })).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Users" })).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Ada" })).toBeInTheDocument();
});

test("shows nothing to an anonymous visitor, whom the client sends to sign in", async () => {
  answer(() => refuse(401, "Security:Unauthenticated"));

  await open("/page");

  expect(container).toBeEmptyDOMElement();
});

test("says that the current user could not be loaded", async () => {
  answer(() => refuse(503, "Web:Unavailable"));

  await open("/page");

  expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong.");
  expect(screen.queryByRole("heading")).not.toBeInTheDocument();
});

// Otherwise, a refused account would be sent to sign in, and refused, without end. A call to the
// API would fail here: nothing answers it.
test("shows the pages open to everyone without asking who the user is", async () => {
  await open("/account/error?code=Account%3AEmailNotVerified");

  expect(await screen.findByText(/email of your account is not verified/)).toBeInTheDocument();
});

// The app does not know the user there: the other pages need it to start again.
test("a page open to everyone has no menu, and a way home that loads the app again", async () => {
  await open("/welcome");
  expect(await screen.findByRole("heading", { name: "/welcome" })).toBeInTheDocument();

  expect(screen.queryByRole("navigation")).not.toBeInTheDocument();
  await act(async () => {
    fireEvent.click(screen.getByRole("link", { name: "Shop" }));
    await Promise.resolve();
  });

  // The browser leaves the page, which jsdom does not do; the router would change it.
  expect(window.location.pathname).toBe("/welcome");
});

test("a document without the element of the app is a mistake that is said", async () => {
  container.id = "";

  await expect(start(app)).rejects.toThrow('id "root"');
});
