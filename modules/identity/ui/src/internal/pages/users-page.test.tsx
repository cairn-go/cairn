import { renderRoutes, server } from "@cairn-go/testkit";
import { act, screen, waitFor, within } from "@testing-library/react";
import { userEvent } from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { expect, test } from "vitest";
import { routes } from "../../index.ts";
import {
  getIdentityUsersGetAssignableRolesMockHandler,
  getIdentityUsersGetListMockHandler,
  getIdentityUsersUpdateRolesMockHandler,
} from "../api/identity.msw.ts";
import { getIdentityUsersGetAssignableRolesQueryKey } from "../api/identity.ts";
import type { IdentityRoleDto, IdentityUserDto } from "../api/model/index.ts";

const everything = ["Identity.Users", "Identity.Users.ManageRoles"];

function role(number: number, name: string): IdentityRoleDto {
  return { id: `0198d0c4-0000-7000-8000-00000000000${String(number)}`, name, isStatic: false };
}
const admin = { ...role(1, "admin"), isStatic: true };
const sales = role(2, "Sales");
const support = role(3, "Support");

function person(number: number, name: string, roles: IdentityRoleDto[] = []): IdentityUserDto {
  const id = `0198d0c4-0000-7000-9000-${String(number).padStart(12, "0")}`;
  return { id, name, email: `${name.toLowerCase()}@example.com`, roles };
}

/** Users named User1, User2 and so on. */
function many(count: number) {
  return Array.from({ length: count }, (_, i) => person(i + 1, `User${String(i + 1)}`));
}

/**
 * Serves these users as the API does: filtered, one page at a time. Returns the texts
 * that the page searches, as it goes.
 */
function serve(users: IdentityUserDto[]) {
  const asked: string[] = [];
  server.use(
    getIdentityUsersGetListMockHandler(({ request }) => {
      const query = new URL(request.url).searchParams;
      const filter = (query.get("filter") ?? "").toLowerCase();
      asked.push(filter);
      const found = users.filter(({ name }) => name.toLowerCase().includes(filter));
      const skipped = Number(query.get("skipCount"));
      return {
        totalCount: found.length,
        items: found.slice(skipped, skipped + Number(query.get("maxResultCount"))),
      };
    }),
  );
  return asked;
}

function listedNames() {
  return screen.getAllByRole("rowheader").map((cell) => cell.textContent);
}

test("lists the users with their roles", async () => {
  serve([person(1, "Ada", [sales, support]), person(2, "Bob")]);

  renderRoutes(routes, "/admin/users", { permissions: everything });

  const row = within(await screen.findByRole("row", { name: /Ada/ }));
  expect(row.getByText("ada@example.com")).toBeInTheDocument();
  expect(row.getByText("Sales")).toBeInTheDocument();
  expect(row.getByText("Support")).toBeInTheDocument();
  expect(listedNames()).toEqual(["Ada", "Bob"]);
});

test("filters the users while the user types, once they pause", async () => {
  const asked = serve([person(1, "Ada"), person(2, "Bob")]);
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, "/admin/users", { permissions: everything });
  await screen.findByText("Bob");

  await user.type(screen.getByRole("searchbox", { name: "Search by name or email" }), "ada ");

  await waitFor(() => {
    expect(listedNames()).toEqual(["Ada"]);
  });
  expect(asked).toEqual(["", "ada"]);
  expect(screen.getByText("Showing 1–1 of 1")).toBeInTheDocument();
  // What was typed is still there, as it was typed.
  expect(screen.getByRole("searchbox")).toHaveValue("ada ");
  expect(router.state.location.search).toEqual({ search: "ada" });
  expect(router.history.length).toBe(1);
});

test("says inside the frame that nobody was found", async () => {
  serve([person(1, "Ada")]);
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/users", { permissions: everything });
  await screen.findByText("Ada");

  await user.type(screen.getByRole("searchbox"), "zoe");

  expect(await screen.findByText("No user was found.")).toBeInTheDocument();
  expect(screen.getByText("Showing 0 of 0")).toBeInTheDocument();
  expect(screen.getByRole("searchbox")).toHaveFocus();
});

test("goes from one page to the next, and back with the browser too", async () => {
  serve(many(21));
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, "/admin/users", { permissions: everything });

  expect(await screen.findByText("Showing 1–10 of 21")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Previous" })).toBeDisabled();

  await user.click(screen.getByRole("button", { name: "Next" }));
  await user.click(screen.getByRole("button", { name: "Next" }));
  expect(await screen.findByText("Showing 21–21 of 21")).toBeInTheDocument();
  await waitFor(() => {
    expect(listedNames()).toEqual(["User21"]);
  });
  expect(screen.getByRole("button", { name: "Next" })).toBeDisabled();
  expect(router.state.location.search).toEqual({ page: 3 });

  await user.click(screen.getByRole("button", { name: "Previous" }));
  expect(await screen.findByText("Showing 11–20 of 21")).toBeInTheDocument();

  act(() => {
    router.history.back();
  });
  expect(await screen.findByText("Showing 21–21 of 21")).toBeInTheDocument();
});

/** Holds the answers of the list from now on, until the returned function is called. */
function holdAnswers(users: IdentityUserDto[]) {
  const held = Promise.withResolvers<null>();
  server.use(
    http.get("*/identity/users", async ({ request }) => {
      await held.promise;
      const skipped = Number(new URL(request.url).searchParams.get("skipCount"));
      return HttpResponse.json({
        totalCount: users.length,
        items: users.slice(skipped, skipped + 10),
      });
    }),
  );
  return () => {
    held.resolve(null);
  };
}

test("the count is about the rows that show, until those of the next page are there", async () => {
  serve(many(21));
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, "/admin/users", { permissions: everything });
  await screen.findByText("Showing 1–10 of 21");
  const answer = holdAnswers(many(21));

  await user.click(screen.getByRole("button", { name: "Next" }));

  await waitFor(() => {
    expect(router.state.location.search).toEqual({ page: 2 });
  });
  expect(listedNames()).toContain("User1");
  expect(screen.getByText("Showing 1–10 of 21")).toBeInTheDocument();

  answer();
  expect(await screen.findByText("Showing 11–20 of 21")).toBeInTheDocument();
  expect(listedNames()).toContain("User11");
});

test("a page after the last one does not look empty while the page before it loads", async () => {
  serve(many(12));
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/users?page=9", { permissions: everything });
  await screen.findByText("There is nothing on this page.");
  const answer = holdAnswers(many(12));

  await user.click(screen.getByRole("button", { name: "Previous" }));

  await waitFor(() => {
    expect(screen.getByRole("button", { name: "Next" })).toBeDisabled();
  });
  expect(screen.getByText("There is nothing on this page.")).toBeInTheDocument();
  expect(screen.getByText("Showing 0 of 12")).toBeInTheDocument();

  answer();
  expect(await screen.findByText("Showing 11–12 of 12")).toBeInTheDocument();
});

test("a new search starts at the first page", async () => {
  serve(many(21));
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, "/admin/users?page=3", { permissions: everything });
  expect(await screen.findByText("Showing 21–21 of 21")).toBeInTheDocument();

  await user.type(screen.getByRole("searchbox"), "user1");

  expect(await screen.findByText("Showing 1–10 of 11")).toBeInTheDocument();
  expect(router.state.location.search).toEqual({ search: "user1" });
});

test("an address finds its search and its page", async () => {
  serve(many(21));

  renderRoutes(routes, "/admin/users?search=1&page=2", { permissions: everything });

  // User1, User10 to User19, and User21.
  expect(await screen.findByText("Showing 11–12 of 12")).toBeInTheDocument();
  expect(listedNames()).toEqual(["User19", "User21"]);
  expect(screen.getByRole("searchbox")).toHaveValue("1");
});

test("the back button brings back the search that was left", async () => {
  serve([person(1, "Ada"), person(2, "Bob")]);
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, "/admin/users?search=ada", { permissions: everything });
  await screen.findByText("Ada");

  await act(() => router.navigate({ href: "/admin/users" }));
  expect(await screen.findByText("Bob")).toBeInTheDocument();
  expect(screen.getByRole("searchbox")).toHaveValue("");
  await user.type(screen.getByRole("searchbox"), "bob");
  await waitFor(() => {
    expect(listedNames()).toEqual(["Bob"]);
  });

  act(() => {
    router.history.back();
  });
  await waitFor(() => {
    expect(listedNames()).toEqual(["Ada"]);
  });
  expect(screen.getByRole("searchbox")).toHaveValue("ada");
});

test("an address after the last page leads back to it", async () => {
  serve(many(12));
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/users?page=9", { permissions: everything });

  expect(await screen.findByText("There is nothing on this page.")).toBeInTheDocument();
  expect(screen.getByText("Showing 0 of 12")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Previous" }));

  expect(await screen.findByText("Showing 11–12 of 12")).toBeInTheDocument();
});

test("a search is dropped with the page that it was typed in", async () => {
  serve([person(1, "Ada")]);
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, "/admin/users", { permissions: everything });
  await screen.findByText("Ada");

  await user.type(screen.getByRole("searchbox"), "ada");
  await act(() => router.navigate({ href: "/admin/roles" }));
  await act(() => delay(350));

  expect(router.state.location.href).toBe("/admin/roles");
});

test("gives and removes roles, but not one that the caller may not assign", async () => {
  const users = [person(1, "Ada", [admin, sales])];
  serve(users);
  server.use(
    getIdentityUsersGetAssignableRolesMockHandler({ items: [sales, support] }),
    getIdentityUsersUpdateRolesMockHandler(async ({ request }) => {
      const { roleIds } = await request.json();
      const updated = person(
        1,
        "Ada",
        [admin, sales, support].filter(({ id }) => roleIds.includes(id)),
      );
      users.splice(0, 1, updated);
      return updated;
    }),
  );
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/users", { permissions: everything });

  await user.click(await screen.findByRole("button", { name: "Edit the roles of Ada" }));
  const dialog = within(screen.getByRole("dialog"));
  expect(await dialog.findByRole("checkbox", { name: "Support" })).not.toBeChecked();
  expect(dialog.getByRole("checkbox", { name: "admin" })).toBeChecked();
  expect(dialog.getByRole("checkbox", { name: "admin" })).toBeDisabled();
  await user.click(dialog.getByRole("checkbox", { name: "Sales" }));
  await user.click(dialog.getByRole("checkbox", { name: "Support" }));
  await user.click(dialog.getByRole("button", { name: "Save" }));

  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
  const row = within(screen.getByRole("row", { name: /Ada/ }));
  expect(await row.findByText("Support")).toBeInTheDocument();
  expect(row.getByText("admin")).toBeInTheDocument();
  expect(row.queryByText("Sales")).not.toBeInTheDocument();
});

test("tells that the roles changed meanwhile, then starts again from the new ones", async () => {
  const users = [person(1, "Ada")];
  serve(users);
  const previous: string[][] = [];
  server.use(
    getIdentityUsersGetAssignableRolesMockHandler({ items: [sales, support] }),
    http.put("*/identity/users/:id/roles", async ({ request }) => {
      const body = (await request.json()) as { previousRoleIds: string[] };
      previous.push(body.previousRoleIds);
      return HttpResponse.json(
        { title: "Conflict", status: 409, detail: "Changed.", code: "Identity:UserRolesChanged" },
        { status: 409 },
      );
    }),
  );
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/users", { permissions: everything });

  await user.click(await screen.findByRole("button", { name: "Edit the roles of Ada" }));
  await user.click(await screen.findByRole("checkbox", { name: "Support" }));
  // Someone else gives Ada the role Sales.
  users.splice(0, 1, person(1, "Ada", [sales]));
  await user.click(screen.getByRole("button", { name: "Save" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "Someone changed the roles of this user meanwhile. Close this window and open it again.",
  );

  await user.click(screen.getByRole("button", { name: "Close" }));
  await user.click(screen.getByRole("button", { name: "Edit the roles of Ada" }));
  expect(await screen.findByRole("checkbox", { name: "Sales" })).toBeChecked();
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => {
    expect(previous).toEqual([[], [sales.id]]);
  });
});

test("the roles of a user stay open when a search takes their row away", async () => {
  serve([person(1, "Ada"), person(2, "Bob")]);
  const saved: unknown[] = [];
  server.use(
    getIdentityUsersGetAssignableRolesMockHandler({ items: [support] }),
    getIdentityUsersUpdateRolesMockHandler(async ({ params, request }) => {
      saved.push([params.id, await request.json()]);
      return person(1, "Ada", [support]);
    }),
  );
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/users", { permissions: everything });
  const button = await screen.findByRole("button", { name: "Edit the roles of Ada" });

  // The dialog opens before the search starts.
  await user.type(screen.getByRole("searchbox"), "bob");
  await user.click(button);
  await user.click(await screen.findByRole("checkbox", { name: "Support" }));
  await waitFor(() => {
    expect(screen.queryByText("ada@example.com")).not.toBeInTheDocument();
  });
  expect(screen.getByRole("checkbox", { name: "Support" })).toBeChecked();
  await user.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() => {
    expect(screen.getByRole("heading", { name: "Users" })).toHaveFocus();
  });
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  expect(saved).toEqual([[person(1, "Ada").id, { roleIds: [support.id], previousRoleIds: [] }]]);
});

test("closing the roles of a user gives the focus back", async () => {
  serve([person(1, "Ada")]);
  server.use(getIdentityUsersGetAssignableRolesMockHandler({ items: [support] }));
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/users", { permissions: everything });
  const button = await screen.findByRole("button", { name: "Edit the roles of Ada" });

  await user.click(button);
  await user.click(screen.getByRole("button", { name: "Close" }));

  await waitFor(() => {
    expect(button).toHaveFocus();
  });
});

test("shows why the roles are refused", async () => {
  serve([person(1, "Ada")]);
  server.use(
    getIdentityUsersGetAssignableRolesMockHandler({ items: [support] }),
    http.put("*/identity/users/:id/roles", () =>
      HttpResponse.json(
        { title: "Forbidden", status: 403, detail: "Not held.", code: "Identity:RoleNotHeld" },
        { status: 403 },
      ),
    ),
  );
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/users", { permissions: everything });

  await user.click(await screen.findByRole("button", { name: "Edit the roles of Ada" }));
  await user.click(await screen.findByRole("checkbox", { name: "Support" }));
  await user.click(screen.getByRole("button", { name: "Save" }));

  expect(await screen.findByRole("alert")).toHaveTextContent(
    "You can only give or remove roles that you have yourself.",
  );
});

test("keeps the choice when the roles are read again in vain", async () => {
  serve([person(1, "Ada")]);
  server.use(getIdentityUsersGetAssignableRolesMockHandler({ items: [support] }));
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, "/admin/users", { permissions: everything });
  await user.click(await screen.findByRole("button", { name: "Edit the roles of Ada" }));
  await user.click(await screen.findByRole("checkbox", { name: "Support" }));

  server.use(http.get("*/identity/users/assignable-roles", () => HttpResponse.error()));
  const { queryClient } = router.options.context;
  await act(() => queryClient.refetchQueries());
  await waitFor(() => {
    expect(queryClient.getQueryState(getIdentityUsersGetAssignableRolesQueryKey())?.status).toBe(
      "error",
    );
  });
  // The page has shown what it makes of the failure.
  await act(() => delay(20));

  expect(screen.getByRole("checkbox", { name: "Support" })).toBeChecked();
});

test("a user who may not manage the roles only sees them", async () => {
  serve([person(1, "Ada", [support])]);

  renderRoutes(routes, "/admin/users", { permissions: ["Identity.Users"] });

  expect(await screen.findByText("Support")).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: /Edit/ })).not.toBeInTheDocument();
});

test("the page is hidden from a user who may not see the users", async () => {
  // Without a handler, a call to the API would fail the test.
  renderRoutes(routes, "/admin/users", { permissions: ["Identity.Roles"] });

  expect(await screen.findByText("Not Found")).toBeInTheDocument();
  expect(screen.queryByRole("heading", { name: "Users" })).not.toBeInTheDocument();
});
