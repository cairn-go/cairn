import { renderRoutes, server } from "@cairn-go/testkit";
import { act, screen, waitFor, within } from "@testing-library/react";
import { userEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";
import { routes } from "../../index.ts";
import type {
  PermissionManagementPermissionGrantInfoDto,
  PermissionManagementUpdatePermissionsDto,
  PermissionManagementUserLookupDto,
} from "../api/model/index.ts";
import {
  getPermissionManagementPermissionsGetMockHandler,
  getPermissionManagementPermissionsUpdateMockHandler,
  getPermissionManagementRolesGetListMockHandler,
  getPermissionManagementUsersGetListMockHandler,
} from "../api/permission-management.msw.ts";

const path = "/admin/permissions";
const permissions = ["PermissionManagement.Grant"];

const support = { id: "0198d0c4-0000-7000-8000-000000000001", name: "Support" };
const ada = person(1, "Ada");

function person(number: number, name: string): PermissionManagementUserLookupDto {
  const id = `0198d0c4-0000-7000-9000-${String(number).padStart(12, "0")}`;
  return { id, name, email: `${name.toLowerCase()}@example.com` };
}

/** Users named User1, User2 and so on. */
function many(count: number) {
  return Array.from({ length: count }, (_, i) => person(i + 1, `User${String(i + 1)}`));
}

/** Serves the role Support and these users as the API does: filtered, one page at a time. */
function serve(...users: PermissionManagementUserLookupDto[]) {
  server.use(
    getPermissionManagementRolesGetListMockHandler({ items: [support] }),
    getPermissionManagementUsersGetListMockHandler(({ request }) => {
      const query = new URL(request.url).searchParams;
      const filter = (query.get("filter") ?? "").toLowerCase();
      const found = users.filter(({ name }) => name.toLowerCase().includes(filter));
      const skipped = Number(query.get("skipCount"));
      return {
        totalCount: found.length,
        items: found.slice(skipped, skipped + Number(query.get("maxResultCount"))),
      };
    }),
  );
}

interface Grants {
  granted: string[];
  /** The permissions that the caller may not change. */
  readOnly?: string[];
  fromSupport?: string[];
}

/** Serves these grants, which the test may change, and returns what the page saves. */
function serveGrants(grants: Grants) {
  const saved: { provider: string; body: PermissionManagementUpdatePermissionsDto }[] = [];
  const providerOf = (request: Request) => {
    const query = new URL(request.url).searchParams;
    return `${query.get("providerName") ?? ""} ${query.get("providerKey") ?? ""}`;
  };
  const permission = (
    name: string,
    parentName = "",
  ): PermissionManagementPermissionGrantInfoDto => ({
    name,
    parentName,
    isGranted: grants.granted.includes(name),
    grantedByRoles: grants.fromSupport?.includes(name) ? ["Support"] : [],
    isEditable: !grants.readOnly?.includes(name),
  });
  server.use(
    getPermissionManagementPermissionsGetMockHandler(() => ({
      entityDisplayName: "Support",
      groups: [
        {
          name: "Identity",
          permissions: [
            permission("Identity.Users"),
            permission("Identity.Users.ManageRoles", "Identity.Users"),
          ],
        },
        {
          name: "BookLibrary",
          permissions: [
            permission("BookLibrary.Books"),
            permission("BookLibrary.Books.Update", "BookLibrary.Books"),
            permission("BookLibrary.Books.Update.Price", "BookLibrary.Books.Update"),
            permission("BookLibrary.Books.Delete", "BookLibrary.Books"),
          ],
        },
      ],
    })),
    getPermissionManagementPermissionsUpdateMockHandler(async ({ request }) => {
      const body = await request.json();
      saved.push({ provider: providerOf(request), body });
      grants.granted = body.grantedNames;
    }),
  );
  return saved;
}

async function openDialog(name: string) {
  const user = userEvent.setup();
  renderRoutes(routes, path, { permissions });
  await user.click(await screen.findByRole("button", { name: `Permissions of ${name}` }));
  await screen.findByRole("region", { name: /^Identity/ });
  return user;
}

/** The permissions of a module, whose title opens and closes them. */
function section(label: string) {
  return screen.getByRole("region", { name: new RegExp(`^${label}`) });
}

function checkbox(name: string) {
  return screen.getByRole("checkbox", { name });
}

function checked() {
  return screen
    .queryAllByRole("checkbox", { checked: true, name: /^(?!Select all)/ })
    .map((box) => box.id)
    .sort();
}

test("lists the roles and the users", async () => {
  serve(ada, person(2, "Bob"));

  renderRoutes(routes, path, { permissions });

  const roles = within(await screen.findByRole("table", { name: "Roles" }));
  expect(roles.getByRole("rowheader", { name: "Support" })).toBeInTheDocument();
  const users = within(await screen.findByRole("table", { name: "Users" }));
  expect(users.getAllByRole("rowheader").map((cell) => cell.textContent)).toEqual(["Ada", "Bob"]);
  expect(users.getByText("ada@example.com")).toBeInTheDocument();
});

test("filters the users while the user types, and the roles apart", async () => {
  serve(ada, person(2, "Bob"));
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, path, { permissions });
  await screen.findByText("Bob");
  expect(screen.getByText("Showing 1–1 of 1")).toBeInTheDocument(); // the roles
  expect(screen.getByText("Showing 1–2 of 2")).toBeInTheDocument();

  await user.type(screen.getByRole("searchbox", { name: "Search by name or email" }), "ada");
  await waitFor(() => {
    expect(screen.queryByText("Bob")).not.toBeInTheDocument();
  });
  expect(screen.getByText("Ada")).toBeInTheDocument();
  expect(screen.getByRole("rowheader", { name: "Support" })).toBeInTheDocument();

  await user.type(screen.getByRole("searchbox", { name: "Search by name" }), "sales");
  expect(await screen.findByText("No role was found.")).toBeInTheDocument();
  expect(screen.getByText("Ada")).toBeInTheDocument();
  expect(router.state.location.search).toEqual({ roleSearch: "sales", userSearch: "ada" });
  expect(router.history.length).toBe(1);

  await user.type(screen.getByRole("searchbox", { name: "Search by name or email" }), "m");
  expect(await screen.findByText("No user was found.")).toBeInTheDocument();
});

test("goes from one page of users to the next and back", async () => {
  serve(...many(21));
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, path, { permissions });
  expect(await screen.findByText("Showing 1–10 of 21")).toBeInTheDocument();

  await user.click(screen.getByRole("button", { name: "Next" }));
  expect(await screen.findByText("Showing 11–20 of 21")).toBeInTheDocument();
  expect(await screen.findByText("User20")).toBeInTheDocument();
  expect(router.state.location.search).toEqual({ userPage: 2 });

  act(() => {
    router.history.back();
  });
  expect(await screen.findByText("Showing 1–10 of 21")).toBeInTheDocument();
});

test("a new search of users starts at their first page, and keeps the one of roles", async () => {
  serve(...many(21));
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, `${path}?roleSearch=supp&userPage=3`, { permissions });
  expect(await screen.findByText("Showing 21–21 of 21")).toBeInTheDocument();

  await user.type(screen.getByRole("searchbox", { name: "Search by name or email" }), "user1");

  expect(await screen.findByText("Showing 1–10 of 11")).toBeInTheDocument();
  expect(router.state.location.search).toEqual({ roleSearch: "supp", userSearch: "user1" });
});

test("the permissions that the address names close on the same search and page", async () => {
  serve(...many(21));
  serveGrants({ granted: [] });
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, `${path}?userSearch=user&userPage=2&user=${ada.id}`, {
    permissions,
  });

  await screen.findByRole("region", { name: /^Identity/ });
  await user.click(screen.getByRole("button", { name: "Close" }));

  expect(await screen.findByText("Showing 11–20 of 21")).toBeInTheDocument();
  expect(router.state.location.search).toEqual({ userSearch: "user", userPage: 2 });
});

test("shows the permissions by module, the children under their parent", async () => {
  serve();
  serveGrants({ granted: ["Identity.Users"] });

  await openDialog("Support");

  const identity = within(section("Identity"));
  expect(identity.getByRole("checkbox", { name: "Users" })).toBeChecked();
  const child = identity.getByRole("checkbox", { name: "Manage roles" });
  expect(child).not.toBeChecked();
  expect(child.closest("ul")?.closest("li")).toContainElement(checkbox("Users"));
  const library = within(section("Book library"));
  expect(library.getAllByRole("checkbox", { name: /^(?!Select all)/ })).toHaveLength(4);
});

test("shows the technical name of each permission under its label", async () => {
  serve();
  serveGrants({ granted: [] });

  await openDialog("Support");

  expect(screen.getByText("BookLibrary.Books.Update.Price")).toBeVisible();
  expect(checkbox("Price")).toHaveAccessibleDescription("BookLibrary.Books.Update.Price");
});

test("a module's permissions close and open again", async () => {
  serve();
  serveGrants({ granted: [] });
  const user = await openDialog("Support");
  const title = screen.getByRole("button", { name: /^Identity/ });
  expect(title).toHaveAttribute("aria-expanded", "true");

  await user.click(title);
  expect(screen.queryByRole("checkbox", { name: "Users" })).not.toBeInTheDocument();
  expect(checkbox("Books")).toBeInTheDocument();

  await user.click(title);
  expect(checkbox("Users")).toBeInTheDocument();
});

test("counts the user's own grants, in all and by module, and the inherited ones apart", async () => {
  serve(ada);
  serveGrants({
    granted: ["Identity.Users", "BookLibrary.Books"],
    fromSupport: ["Identity.Users", "Identity.Users.ManageRoles", "BookLibrary.Books.Delete"],
  });
  const user = await openDialog("Ada");

  expect(screen.getByText("2 / 6 granted")).toBeInTheDocument();
  expect(screen.getByText("3 inherited")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: /^Identity.*1 \/ 2 granted$/ })).toBeInTheDocument();
  expect(
    screen.getByRole("button", { name: /^Book library.*1 \/ 4 granted$/ }),
  ).toBeInTheDocument();

  await user.click(checkbox("Price"));

  expect(screen.getByText("4 / 6 granted")).toBeInTheDocument();
  expect(screen.getByText("3 inherited")).toBeInTheDocument();
  expect(
    screen.getByRole("button", { name: /^Book library.*3 \/ 4 granted$/ }),
  ).toBeInTheDocument();
});

test("does not speak of inherited permissions when there are none", async () => {
  serve();
  serveGrants({ granted: [] });

  await openDialog("Support");

  expect(screen.queryByText(/inherited/i)).not.toBeInTheDocument();
});

test("says when only a part of what is under a permission is granted", async () => {
  serve();
  serveGrants({ granted: ["BookLibrary.Books"] });
  const user = await openDialog("Support");
  expect(screen.queryByText("Partial")).not.toBeInTheDocument();

  await user.click(checkbox("Delete"));
  expect(checkbox("Books")).toHaveAccessibleDescription("BookLibrary.Books Partial");
  expect(checkbox("Books")).toBeChecked();

  await user.click(checkbox("Price"));
  expect(screen.queryByText("Partial")).not.toBeInTheDocument();
});

/** The labels of the permissions that show, in their order. */
function shown() {
  return screen
    .queryAllByRole("checkbox", { name: /^(?!Select all)/ })
    .map((box) => document.getElementById(box.getAttribute("aria-labelledby") ?? "")?.textContent);
}

test.each([
  { by: "label", text: " manage ROLES", found: ["Users", "Manage roles"] },
  { by: "technical name", text: "books.update.p", found: ["Books", "Update", "Price"] },
  { by: "label of a module", text: "book lib", found: ["Books", "Update", "Price", "Delete"] },
])("finds a permission by $by, and shows it under its parents", async ({ text, found }) => {
  serve();
  serveGrants({ granted: ["Identity.Users"] });
  const user = await openDialog("Support");

  await user.type(screen.getByRole("searchbox", { name: "Search permissions" }), text);

  expect(shown()).toEqual(found);
  // The counts stay about everything.
  expect(screen.getByText("1 / 6 granted")).toBeInTheDocument();
});

test("a search opens the sections it finds, and says when it finds nothing", async () => {
  serve();
  const saved = serveGrants({ granted: [] });
  const user = await openDialog("Support");
  await user.click(screen.getByRole("button", { name: /^Identity/ }));
  const search = screen.getByRole("searchbox", { name: "Search permissions" });

  await user.type(search, "users");
  expect(shown()).toEqual(["Users", "Manage roles"]);

  await user.type(search, "xyz{Enter}");
  expect(screen.getByText("No permission was found.")).toBeInTheDocument();
  expect(checkbox("Select all")).toBeDisabled();
  // Enter searches, and does not save.
  expect(screen.getByRole("dialog")).toBeInTheDocument();
  expect(saved).toEqual([]);
});

test("grants everything at once, then revokes it", async () => {
  serve();
  serveGrants({ granted: ["BookLibrary.Books"] });
  const user = await openDialog("Support");
  expect(checkbox("Select all")).toBePartiallyChecked();

  await user.click(checkbox("Select all"));
  expect(checkbox("Select all")).toBeChecked();
  expect(screen.getByText("6 / 6 granted")).toBeInTheDocument();

  await user.click(checkbox("Select all"));
  expect(checkbox("Select all")).not.toBeChecked();
  expect(screen.getByText("0 / 6 granted")).toBeInTheDocument();
});

test("grants the permissions of one module at once", async () => {
  serve();
  serveGrants({ granted: [] });
  const user = await openDialog("Support");

  await user.click(checkbox("Select all in Identity"));

  expect(checked()).toEqual(["Identity.Users", "Identity.Users.ManageRoles"]);
  expect(checkbox("Select all in Identity")).toBeChecked();
  expect(checkbox("Select all in Book library")).not.toBeChecked();
  expect(checkbox("Select all")).toBePartiallyChecked();
});

test("selecting all grants only what the search finds, with its parents", async () => {
  serve();
  serveGrants({ granted: [] });
  const user = await openDialog("Support");
  const search = screen.getByRole("searchbox", { name: "Search permissions" });
  await user.type(search, "price");

  await user.click(checkbox("Select all"));
  expect(checkbox("Select all")).toBeChecked();
  await user.clear(search);

  expect(checked()).toEqual([
    "BookLibrary.Books",
    "BookLibrary.Books.Update",
    "BookLibrary.Books.Update.Price",
  ]);
});

test.each(["Select all", "Select all in Book library"])(
  "%s under a search revokes what it finds, and leaves its parents",
  async (box) => {
    serve();
    serveGrants({
      granted: [
        "BookLibrary.Books",
        "BookLibrary.Books.Update",
        "BookLibrary.Books.Update.Price",
        "BookLibrary.Books.Delete",
      ],
    });
    const user = await openDialog("Support");
    const search = screen.getByRole("searchbox", { name: "Search permissions" });
    await user.type(search, "price");
    expect(checkbox(box)).toBeChecked();

    await user.click(checkbox(box));
    expect(checkbox(box)).not.toBeChecked();
    await user.clear(search);

    expect(checked()).toEqual([
      "BookLibrary.Books",
      "BookLibrary.Books.Delete",
      "BookLibrary.Books.Update",
    ]);
  },
);

test("selecting all under a search revokes the descendants of what it finds", async () => {
  serve();
  serveGrants({
    granted: ["BookLibrary.Books", "BookLibrary.Books.Update", "BookLibrary.Books.Update.Price"],
  });
  const user = await openDialog("Support");
  const search = screen.getByRole("searchbox", { name: "Search permissions" });
  // Only Update has this label: Price is found by its technical name too.
  await user.type(search, "books.update");

  await user.click(checkbox("Select all"));
  await user.clear(search);

  expect(checked()).toEqual(["BookLibrary.Books"]);
});

test("selecting all tells of what the search finds, not of its parents", async () => {
  serve();
  serveGrants({
    granted: ["BookLibrary.Books", "BookLibrary.Books.Update"],
    readOnly: ["BookLibrary.Books.Delete"],
  });
  const user = await openDialog("Support");
  const search = screen.getByRole("searchbox", { name: "Search permissions" });

  await user.type(search, "price");
  expect(checkbox("Select all")).not.toBeChecked();
  expect(checkbox("Select all")).not.toBePartiallyChecked();

  await user.clear(search);
  await user.type(search, "delete");
  // Books shows and could change, but it is not what is searched.
  expect(checkbox("Select all")).toBeDisabled();
  expect(checkbox("Select all in Book library")).toBeDisabled();
});

test("selecting all acts on the whole module that the search finds by its name", async () => {
  serve();
  serveGrants({ granted: ["Identity.Users"] });
  const user = await openDialog("Support");
  const search = screen.getByRole("searchbox", { name: "Search permissions" });
  await user.type(search, "book library");

  await user.click(checkbox("Select all"));
  expect(screen.getByText("5 / 6 granted")).toBeInTheDocument();

  await user.click(checkbox("Select all"));
  await user.clear(search);
  expect(checked()).toEqual(["Identity.Users"]);
});

test("revoking what the search shows revokes the descendants that it hides, and nothing else", async () => {
  serve();
  serveGrants({
    granted: ["Identity.Users", "BookLibrary.Books", "BookLibrary.Books.Delete"],
  });
  const user = await openDialog("Support");
  const search = screen.getByRole("searchbox", { name: "Search permissions" });
  await user.type(search, "price");

  await user.click(checkbox("Books"));
  await user.clear(search);

  expect(checked()).toEqual(["Identity.Users"]);
});

test("selecting all leaves out what would touch a permission that the caller may not change", async () => {
  serve();
  const saved = serveGrants({
    granted: ["BookLibrary.Books", "BookLibrary.Books.Delete"],
    readOnly: ["Identity.Users", "BookLibrary.Books.Delete"],
  });
  const user = await openDialog("Support");
  // Manage roles would grant Users.
  expect(checkbox("Select all in Identity")).toBeDisabled();

  await user.click(checkbox("Select all"));
  expect(checked()).toEqual([
    "BookLibrary.Books",
    "BookLibrary.Books.Delete",
    "BookLibrary.Books.Update",
    "BookLibrary.Books.Update.Price",
  ]);
  expect(checkbox("Select all")).toBePartiallyChecked();

  // Nothing more can be granted: it revokes, but Books, which would revoke Delete.
  await user.click(checkbox("Select all"));
  expect(checked()).toEqual(["BookLibrary.Books", "BookLibrary.Books.Delete"]);

  await user.click(checkbox("Select all"));
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => {
    expect(saved.map(({ body }) => body.grantedNames.toSorted())).toEqual([
      [
        "BookLibrary.Books",
        "BookLibrary.Books.Delete",
        "BookLibrary.Books.Update",
        "BookLibrary.Books.Update.Price",
      ],
    ]);
  });
});

test("selecting all grants the inherited permissions too", async () => {
  serve(ada);
  serveGrants({ granted: [], fromSupport: ["Identity.Users"] });
  const user = await openDialog("Ada");

  await user.click(checkbox("Select all in Identity"));

  expect(checked()).toEqual(["Identity.Users", "Identity.Users.ManageRoles"]);
});

test("neither closes nor changes while it saves, to say what is refused", async () => {
  serve();
  serveGrants({ granted: [] });
  const answer = Promise.withResolvers<null>();
  server.use(
    http.put("*/permission-management/permissions", async () => {
      await answer.promise;
      const code = "PermissionManagement:PermissionNotHeld";
      return HttpResponse.json({ title: "", status: 403, detail: "", code }, { status: 403 });
    }),
  );
  const user = await openDialog("Support");
  await user.click(checkbox("Books"));
  await user.click(screen.getByRole("button", { name: "Save" }));

  await user.keyboard("{Escape}");
  await user.click(checkbox("Users"));
  expect(screen.getByRole("button", { name: "Cancel" })).toBeDisabled();
  expect(checked()).toEqual(["BookLibrary.Books"]);

  answer.resolve(null);
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "You can only grant or revoke permissions that you have yourself.",
  );
  await user.click(screen.getByRole("button", { name: "Cancel" }));
  await user.click(screen.getByRole("button", { name: "Permissions of Support" }));
  await screen.findByRole("region", { name: /^Identity/ });
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
});

test("saving without a change closes the dialog, without a call", async () => {
  serve();
  const saved = serveGrants({ granted: ["Identity.Users", "BookLibrary.Books"] });
  const user = await openDialog("Support");

  // Back to what it was, in another order.
  await user.click(checkbox("Users"));
  await user.click(checkbox("Users"));
  await user.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
  expect(saved).toEqual([]);
  expect(screen.getByRole("button", { name: "Permissions of Support" })).toHaveFocus();
});

test.each([
  { list: "the roles", row: "Support", searchbox: "Search by name", gone: "Support" },
  { list: "the users", row: "Ada", searchbox: "Search by name or email", gone: "Ada" },
])("stays open when a search takes its row away from $list", async ({ row, searchbox, gone }) => {
  serve(ada);
  serveGrants({ granted: [] });
  const user = userEvent.setup();
  renderRoutes(routes, path, { permissions });
  const button = await screen.findByRole("button", { name: `Permissions of ${row}` });

  // The dialog opens before the search starts.
  await user.type(screen.getByRole("searchbox", { name: searchbox }), "zoe");
  await user.click(button);
  await user.click(await screen.findByRole("checkbox", { name: "Books" }));
  await waitFor(() => {
    expect(screen.queryByText(gone)).not.toBeInTheDocument();
  });
  expect(checkbox("Books")).toBeChecked();

  await user.click(screen.getByRole("button", { name: "Cancel" }));
  // Its button is gone: the keyboard goes on from the top of the page.
  await waitFor(() => {
    expect(screen.getByRole("heading", { name: "Permissions" })).toHaveFocus();
  });
});

test("cancelling saves nothing, and gives the focus back", async () => {
  serve();
  const saved = serveGrants({ granted: [] });
  const user = await openDialog("Support");

  await user.click(checkbox("Books"));
  await user.click(screen.getByRole("button", { name: "Cancel" }));

  await waitFor(() => {
    expect(screen.getByRole("button", { name: "Permissions of Support" })).toHaveFocus();
  });
  expect(saved).toEqual([]);
  await user.click(screen.getByRole("button", { name: "Permissions of Support" }));
  await screen.findByRole("region", { name: /^Identity/ });
  expect(checked()).toEqual([]);
});

test("grants permissions to a role, then shows them", async () => {
  serve();
  const saved = serveGrants({ granted: ["Identity.Users"] });
  const user = await openDialog("Support");

  await user.click(checkbox("Books"));
  await user.click(checkbox("Users"));
  await user.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
  expect(saved).toEqual([
    {
      provider: `R ${support.id}`,
      body: { grantedNames: ["BookLibrary.Books"], previousGrantedNames: ["Identity.Users"] },
    },
  ]);
  await user.click(screen.getByRole("button", { name: "Permissions of Support" }));
  await screen.findByRole("region", { name: /^Identity/ });
  expect(checked()).toEqual(["BookLibrary.Books"]);
});

test("grants a permission to a user, and shows what their roles give them", async () => {
  serve(ada);
  const saved = serveGrants({ granted: [], fromSupport: ["Identity.Users"] });
  const user = await openDialog("Ada");

  expect(checkbox("Users")).not.toBeChecked();
  expect(checkbox("Users")).toHaveAccessibleDescription("Identity.Users Inherited from Support");
  await user.click(checkbox("Users"));
  await user.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() => {
    expect(saved).toEqual([
      {
        provider: `U ${ada.id}`,
        body: { grantedNames: ["Identity.Users"], previousGrantedNames: [] },
      },
    ]);
  });
});

test("a permission is granted with its ancestors, and revoked with its descendants", async () => {
  serve();
  serveGrants({ granted: ["Identity.Users"] });
  const user = await openDialog("Support");

  await user.click(checkbox("Price"));
  await user.click(checkbox("Delete"));
  expect(checked()).toEqual([
    "BookLibrary.Books",
    "BookLibrary.Books.Delete",
    "BookLibrary.Books.Update",
    "BookLibrary.Books.Update.Price",
    "Identity.Users",
  ]);

  await user.click(checkbox("Update"));
  expect(checked()).toEqual(["BookLibrary.Books", "BookLibrary.Books.Delete", "Identity.Users"]);

  await user.click(checkbox("Books"));
  expect(checked()).toEqual(["Identity.Users"]);
});

test("disables what the caller may not change, alone or with another permission", async () => {
  serve();
  serveGrants({
    granted: ["BookLibrary.Books", "BookLibrary.Books.Delete"],
    readOnly: ["Identity.Users", "BookLibrary.Books.Delete"],
  });

  await openDialog("Support");

  expect(checkbox("Users")).toBeDisabled();
  expect(checkbox("Manage roles")).toBeDisabled(); // it would grant Users
  expect(checkbox("Delete")).toBeDisabled();
  expect(checkbox("Books")).toBeDisabled(); // it would revoke Delete
  expect(checkbox("Update")).toBeEnabled();
});

test.each([
  {
    status: 409,
    code: "PermissionManagement:GrantsChanged",
    text: "Someone changed these permissions meanwhile. Close this window and open it again.",
  },
  {
    status: 403,
    code: "PermissionManagement:PermissionNotHeld",
    text: "You can only grant or revoke permissions that you have yourself.",
  },
  { status: 404, code: "Identity:RoleNotFound", text: "This role no longer exists." },
])("tells why a change is refused: $code", async ({ status, code, text }) => {
  serve();
  serveGrants({ granted: [] });
  server.use(
    http.put("*/permission-management/permissions", () =>
      HttpResponse.json({ title: "Refused", status, detail: "Refused.", code }, { status }),
    ),
  );
  const user = await openDialog("Support");

  await user.click(checkbox("Books"));
  await user.click(screen.getByRole("button", { name: "Save" }));

  expect(await screen.findByRole("alert")).toHaveTextContent(text);
  expect(checkbox("Books")).toBeChecked();
});

test("opens again on the grants that someone else has changed", async () => {
  serve();
  const grants: Grants = { granted: [] };
  const saved = serveGrants(grants);
  const user = await openDialog("Support");
  await user.click(checkbox("Books"));
  await user.click(screen.getByRole("button", { name: "Close" }));

  grants.granted = ["Identity.Users"];
  await user.click(screen.getByRole("button", { name: "Permissions of Support" }));
  await screen.findByRole("region", { name: /^Identity/ });
  expect(checked()).toEqual(["Identity.Users"]);
  await user.click(checkbox("Books"));
  await user.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() => {
    expect(saved.map(({ body }) => body.previousGrantedNames)).toEqual([["Identity.Users"]]);
  });
});

test("keeps what was ticked when reading the permissions again fails", async () => {
  serve();
  serveGrants({ granted: [] });
  const user = await openDialog("Support");
  await user.click(checkbox("Books"));
  let calls = 0;
  server.use(
    http.get("*/permission-management/permissions", () => {
      calls += 1;
      return HttpResponse.json(
        { title: "Error", status: 500, detail: "Failed.", code: "Web:Unexpected" },
        { status: 500 },
      );
    }),
  );

  // TanStack Query reads again when the user comes back to the page.
  window.dispatchEvent(new Event("visibilitychange"));
  await waitFor(() => {
    expect(calls).toBe(1);
  });
  await new Promise((resolve) => setTimeout(resolve, 50));

  expect(checkbox("Books")).toBeChecked();
});

test("the page is hidden from a user who may not grant permissions", async () => {
  // Without a handler, a call to the API would fail the test.
  renderRoutes(routes, path, { permissions: ["Identity.Users", "Identity.Roles"] });

  expect(await screen.findByText("Not Found")).toBeInTheDocument();
  expect(screen.queryByRole("heading", { name: "Permissions" })).not.toBeInTheDocument();
});

test("shows the API's refusal", async () => {
  serve();
  server.use(
    http.get("*/permission-management/roles", () =>
      HttpResponse.json(
        {
          title: "Forbidden",
          status: 403,
          detail: "Missing.",
          code: "Authorization:PermissionNotGranted",
        },
        { status: 403 },
      ),
    ),
  );

  renderRoutes(routes, path, { permissions });

  expect(await screen.findByRole("alert")).toHaveTextContent("You are not allowed to do this.");
});

test.each([
  { address: `role=${support.id}`, provider: `R ${support.id}` },
  { address: `user=${ada.id}`, provider: `U ${ada.id}` },
])("opens on the permissions of the $address", async ({ address, provider }) => {
  serve();
  const saved = serveGrants({ granted: [] });
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, `${path}?${address}`, { permissions });

  // The API gives the name: the lists may not show this user.
  await screen.findByRole("dialog", { name: "Permissions of Support" });
  await user.click(await screen.findByRole("checkbox", { name: "Books" }));
  await user.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
  expect(saved.map((save) => save.provider)).toEqual([provider]);
  // A reload does not open it again, and the keyboard goes on from the page.
  expect(router.state.location.search).toEqual({});
  expect(screen.getByRole("heading", { name: "Permissions" })).toHaveFocus();
});

test("says that the role of the address no longer exists", async () => {
  serve();
  server.use(
    http.get("*/permission-management/permissions", () =>
      HttpResponse.json(
        { title: "", status: 404, detail: "", code: "Identity:RoleNotFound" },
        { status: 404 },
      ),
    ),
  );

  renderRoutes(routes, `${path}?role=${support.id}`, { permissions });

  const dialog = within(await screen.findByRole("dialog", { name: "Permissions" }));
  expect(await dialog.findByRole("alert")).toHaveTextContent("This role no longer exists.");
});
