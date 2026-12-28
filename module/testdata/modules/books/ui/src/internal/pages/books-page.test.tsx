import type { ApiError } from "@cairn-go/client";
import { renderRoutes, server } from "@cairn-go/testkit";
import { screen, within } from "@testing-library/react";
import { userEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { expect, expectTypeOf, test } from "vitest";
import { routes } from "../../index.ts";
import type { BooksCreateMutationError } from "../api/books.ts";
import { getBooksCreateMockHandler, getBooksListTitlesMockHandler } from "../api/books.msw.ts";

test("lists the titles of the catalogue", async () => {
  server.use(getBooksListTitlesMockHandler(["Emma", "Persuasion"]));

  renderRoutes(routes, "/books");

  const list = await screen.findByRole("list", { name: "Catalogue" });
  expect(
    within(list)
      .getAllByRole("listitem")
      .map((item) => item.textContent),
  ).toEqual(["Emma", "Persuasion"]);
});

test("adds a book, which then appears in the catalogue", async () => {
  const titles = ["Emma"];
  server.use(
    getBooksListTitlesMockHandler(() => titles),
    getBooksCreateMockHandler(async ({ request }) => {
      const book = await request.json();
      titles.push(book.title);
      return book;
    }),
  );
  const user = userEvent.setup();
  renderRoutes(routes, "/books");

  await user.type(await screen.findByLabelText("Title"), "Persuasion");
  await user.click(screen.getByRole("button", { name: "Add" }));

  expect(await screen.findByText("Persuasion")).toBeInTheDocument();
  expect(screen.getByLabelText("Title")).toHaveValue("");
});

test("refuses an empty title without calling the API", async () => {
  server.use(getBooksListTitlesMockHandler([]));
  const user = userEvent.setup();
  renderRoutes(routes, "/books");

  await user.click(await screen.findByRole("button", { name: "Add" }));

  expect(await screen.findByRole("alert")).toHaveTextContent("This field is required.");
  expect(screen.getByLabelText("Title")).toBeInvalid();
});

test("shows the API's refusal, translated from its code", async () => {
  server.use(
    getBooksListTitlesMockHandler(["Emma"]),
    http.post("*/books", () =>
      HttpResponse.json(
        { title: "Conflict", status: 409, detail: "Taken.", code: "Books:TitleTaken" },
        { status: 409 },
      ),
    ),
  );
  const user = userEvent.setup();
  renderRoutes(routes, "/books");

  await user.type(await screen.findByLabelText("Title"), "Emma");
  await user.click(screen.getByRole("button", { name: "Add" }));

  expect(await screen.findByRole("alert")).toHaveTextContent(
    "The catalogue already has this title.",
  );
});

test("the generated client throws the errors of the client package", () => {
  // Checked by the compiler.
  expectTypeOf<BooksCreateMutationError>().toEqualTypeOf<ApiError>();
});
