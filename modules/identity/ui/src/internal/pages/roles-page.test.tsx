import { renderRoutes, server } from "@cairn-go/testkit";
import { screen, waitFor, within } from "@testing-library/react";
import { userEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";
import { routes } from "../../index.ts";
import {
  getIdentityRolesCreateMockHandler,
  getIdentityRolesDeleteMockHandler,
  getIdentityRolesGetListMockHandler,
  getIdentityRolesUpdateMockHandler,
} from "../api/identity.msw.ts";
import type { IdentityRoleDto } from "../api/model/index.ts";

const everything = [
  "Identity.Roles",
  "Identity.Roles.Create",
  "Identity.Roles.Update",
  "Identity.Roles.Delete",
];

const admin: IdentityRoleDto = {
  id: "0198d0c4-0000-7000-8000-000000000001",
  name: "admin",
  isStatic: true,
};
const support: IdentityRoleDto = {
  id: "0198d0c4-0000-7000-8000-000000000002",
  name: "Support",
  isStatic: false,
};

/** Serves these roles, which the test may change. */
function serve(...roles: IdentityRoleDto[]) {
  server.use(getIdentityRolesGetListMockHandler(() => ({ items: roles })));
  return roles;
}

async function rowOf(name: string) {
  return within(await screen.findByRole("row", { name: new RegExp(name) }));
}

test("lists the roles, and protects the static one", async () => {
  serve(admin, support);

  renderRoutes(routes, "/admin/roles", { permissions: everything });

  const table = await screen.findByRole("table", { name: "Roles" });
  expect(
    within(table)
      .getAllByRole("rowheader")
      .map((cell) => cell.textContent),
  ).toEqual(["admin", "Support"]);
  expect((await rowOf("admin")).queryByRole("button")).not.toBeInTheDocument();
  expect((await rowOf("Support")).getAllByRole("button")).toHaveLength(2);
});

test("searches the roles by name, and keeps the search in the address", async () => {
  serve(admin, support);
  const user = userEvent.setup();
  const { router } = renderRoutes(routes, "/admin/roles", { permissions: everything });
  expect(await screen.findByText("Showing 1–2 of 2")).toBeInTheDocument();

  await user.type(screen.getByRole("searchbox", { name: "Search by name" }), "supp");

  expect(await screen.findByText("Showing 1–1 of 1")).toBeInTheDocument();
  expect(screen.queryByRole("rowheader", { name: "admin" })).not.toBeInTheDocument();
  expect(router.state.location.search).toEqual({ search: "supp" });
  expect(router.history.length).toBe(1);

  await user.type(screen.getByRole("searchbox"), "ly");
  expect(await screen.findByText("No role was found.")).toBeInTheDocument();
  expect(screen.getByText("Showing 0 of 0")).toBeInTheDocument();
});

test("an address finds its search, and every role that has it on one page", async () => {
  serve(
    admin,
    ...Array.from({ length: 12 }, (_, i) => ({
      ...support,
      id: String(i),
      name: `Team ${String(i)}`,
    })),
  );

  renderRoutes(routes, "/admin/roles?search=team", { permissions: everything });

  expect(await screen.findByText("Showing 1–12 of 12")).toBeInTheDocument();
  expect(screen.getAllByRole("rowheader")).toHaveLength(12);
  expect(screen.queryByRole("button", { name: "Next" })).not.toBeInTheDocument();
});

test("creates a role, which then appears in the list", async () => {
  const roles = serve(admin);
  server.use(
    getIdentityRolesCreateMockHandler(async ({ request }) => {
      const role = { ...support, ...(await request.json()) };
      roles.push(role);
      return role;
    }),
  );
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/roles", { permissions: everything });

  await user.click(await screen.findByRole("button", { name: "New role" }));
  await user.type(screen.getByLabelText("Name"), "Accounting");
  await user.click(screen.getByRole("button", { name: "Create" }));

  expect(await screen.findByRole("rowheader", { name: "Accounting" })).toBeInTheDocument();
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

test("refuses an empty name without calling the API", async () => {
  serve(admin);
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/roles", { permissions: everything });

  await user.click(await screen.findByRole("button", { name: "New role" }));
  await user.click(screen.getByRole("button", { name: "Create" }));

  expect(await screen.findByRole("alert")).toHaveTextContent("This field is required.");
  expect(screen.getByLabelText("Name")).toBeInvalid();
});

test("renames a role", async () => {
  const roles = serve(admin, support);
  server.use(
    getIdentityRolesUpdateMockHandler(async ({ params, request }) => {
      const role = { ...support, ...(await request.json()) };
      roles.splice(
        roles.findIndex(({ id }) => id === params.id),
        1,
        role,
      );
      return role;
    }),
  );
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/roles", { permissions: everything });

  await user.click(await screen.findByRole("button", { name: "Rename Support" }));
  const name = screen.getByLabelText("Name");
  expect(name).toHaveValue("Support");
  await user.clear(name);
  await user.type(name, "Helpdesk");
  await user.click(screen.getByRole("button", { name: "Rename" }));

  expect(await screen.findByRole("rowheader", { name: "Helpdesk" })).toBeInTheDocument();
  expect(screen.queryByRole("rowheader", { name: "Support" })).not.toBeInTheDocument();
});

test("shows why a name is refused, and keeps it to correct it", async () => {
  serve(admin, support);
  server.use(
    http.put("*/identity/roles/:id", () =>
      HttpResponse.json(
        { title: "Conflict", status: 409, detail: "Taken.", code: "Identity:RoleNameTaken" },
        { status: 409 },
      ),
    ),
  );
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/roles", { permissions: everything });

  await user.click(await screen.findByRole("button", { name: "Rename Support" }));
  await user.type(screen.getByLabelText("Name"), " 2");
  await user.click(screen.getByRole("button", { name: "Rename" }));

  expect(await screen.findByRole("alert")).toHaveTextContent("Another role already has this name.");
  expect(screen.getByLabelText("Name")).toHaveValue("Support 2");
});

test("deletes a role once confirmed", async () => {
  const roles = serve(admin, support);
  server.use(
    getIdentityRolesDeleteMockHandler(({ params }) => {
      roles.splice(
        roles.findIndex(({ id }) => id === params.id),
        1,
      );
    }),
  );
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/roles", { permissions: everything });

  await user.click(await screen.findByRole("button", { name: "Delete Support" }));
  await user.click(screen.getByRole("button", { name: "Cancel" }));
  expect(screen.getByRole("rowheader", { name: "Support" })).toBeInTheDocument();

  await user.click(screen.getByRole("button", { name: "Delete Support" }));
  await user.click(screen.getByRole("button", { name: "Delete" }));

  await waitFor(() => {
    expect(screen.queryByRole("rowheader", { name: "Support" })).not.toBeInTheDocument();
  });
  // Its button is gone: the keyboard goes on from the top of the list.
  await waitFor(() => {
    expect(screen.getByRole("heading", { name: "Roles" })).toHaveFocus();
  });
});

test("a role renamed out of the search leaves the focus to the page", async () => {
  const roles = serve(admin, support);
  server.use(
    getIdentityRolesUpdateMockHandler(async ({ request }) => {
      const role = { ...support, ...(await request.json()) };
      roles.splice(1, 1, role);
      return role;
    }),
  );
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/roles?search=supp", { permissions: everything });

  await user.click(await screen.findByRole("button", { name: "Rename Support" }));
  await user.clear(screen.getByLabelText("Name"));
  await user.type(screen.getByLabelText("Name"), "Helpdesk{Enter}");

  expect(await screen.findByText("No role was found.")).toBeInTheDocument();
  await waitFor(() => {
    expect(screen.getByRole("heading", { name: "Roles" })).toHaveFocus();
  });
});

test.each([
  { button: "Rename Support", dialog: "Rename Support" },
  { button: "Delete Support", dialog: "Delete Support?" },
])("$dialog stays open when a search takes the row away", async ({ button, dialog }) => {
  serve(admin, support);
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/roles", { permissions: everything });
  const opener = await screen.findByRole("button", { name: button });

  // The dialog opens before the search starts.
  await user.type(screen.getByRole("searchbox"), "zoe");
  await user.click(opener);
  expect(await screen.findByText("No role was found.")).toBeInTheDocument();

  expect(screen.getByRole("dialog", { name: dialog })).toBeInTheDocument();
  await user.keyboard("{Escape}");
  await waitFor(() => {
    expect(screen.getByRole("heading", { name: "Roles" })).toHaveFocus();
  });
});

test("a dialog that closes gives the focus back to the button of its row", async () => {
  serve(admin, support);
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/roles", { permissions: everything });

  for (const name of ["Rename Support", "Delete Support"]) {
    const button = await screen.findByRole("button", { name });
    await user.click(button);
    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(button).toHaveFocus();
    });
  }
});

test("says why a role is not deleted, until the dialog is opened again", async () => {
  serve(admin, support);
  server.use(http.delete("*/identity/roles/:id", () => HttpResponse.json({}, { status: 500 })));
  const user = userEvent.setup();
  renderRoutes(routes, "/admin/roles", { permissions: everything });

  await user.click(await screen.findByRole("button", { name: "Delete Support" }));
  await user.click(screen.getByRole("button", { name: "Delete" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong.");

  await user.click(screen.getByRole("button", { name: "Cancel" }));
  await user.click(screen.getByRole("button", { name: "Delete Support" }));
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
});

test("shows only the actions that the user's permissions allow", async () => {
  serve(admin, support);

  renderRoutes(routes, "/admin/roles", { permissions: ["Identity.Roles"] });

  expect(await screen.findByRole("rowheader", { name: "Support" })).toBeInTheDocument();
  expect(screen.queryByRole("button")).not.toBeInTheDocument();
});

test("the page is hidden from a user who may not see the roles", async () => {
  // Without a handler, a call to the API would fail the test.
  renderRoutes(routes, "/admin/roles", { permissions: ["Identity.Users"] });

  expect(await screen.findByText("Not Found")).toBeInTheDocument();
  expect(screen.queryByRole("heading", { name: "Roles" })).not.toBeInTheDocument();
});

test("shows the API's refusal", async () => {
  server.use(
    http.get("*/identity/roles", () =>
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

  renderRoutes(routes, "/admin/roles", { permissions: everything });

  expect(await screen.findByRole("alert")).toHaveTextContent("You are not allowed to do this.");
});
