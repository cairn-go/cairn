import { renderRoutes } from "@cairn-go/testkit";
import { screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { publicPaths, routes } from "../../index.ts";

test.each([
  ["Account:EmailNotVerified", /email of your account is not verified/],
  ["Account:SignInExpired", /no longer valid/],
  ["Account:SignInFailed", /Signing in failed/],
  ["Account:SignOutIncomplete", /signed out of this application/],
])("explains %s, and offers to sign in with any account", async (code, explanation) => {
  renderRoutes(routes, `/account/error?code=${encodeURIComponent(code)}`);

  expect(await screen.findByText(explanation)).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Sign in" })).toHaveAttribute(
    "href",
    "/auth/login?selectAccount=true",
  );
});

test("a user who could not sign out goes back to the app", async () => {
  renderRoutes(routes, "/account/error?code=Account%3ASignOutFailed");

  expect(await screen.findByText(/still signed in/)).toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Back" })).toHaveAttribute("href", "/");
  expect(screen.queryByRole("link", { name: "Sign in" })).not.toBeInTheDocument();
});

test.each(["", "?code=Somebody%27s+text", "?code=12"])(
  "shows nothing of an unknown code (%s)",
  async (search) => {
    renderRoutes(routes, `/account/error${search}`);

    expect(await screen.findByText("Something went wrong. Please try again.")).toBeInTheDocument();
    expect(screen.queryByText(/Somebody/)).not.toBeInTheDocument();
  },
);

test("the page is open to who is not signed in", () => {
  expect(publicPaths).toEqual(["/account/error"]);
});
