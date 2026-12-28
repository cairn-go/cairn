import { server } from "@cairn-go/testkit";
import { http, HttpResponse } from "msw";
import { beforeEach, expect, test, vi } from "vitest";
import { leaveTo } from "./browser.ts";
import { ApiError, request, signInUrl } from "./index.ts";

vi.mock("./browser.ts", () => ({ leaveTo: vi.fn() }));

beforeEach(() => {
  vi.mocked(leaveTo).mockClear();
  window.history.replaceState(null, "", "/");
});

test("calls the API under its base path, with the session cookie, and returns the body", async () => {
  let received: Request | undefined;
  server.use(
    http.post("*/api/books", ({ request }) => {
      received = request;
      return HttpResponse.json({ title: "Emma" }, { status: 201 });
    }),
  );

  const book = await request<{ title: string }>("/books", { method: "POST", body: "{}" });

  expect(book).toEqual({ title: "Emma" });
  expect(received?.credentials).toBe("same-origin");
});

test("returns nothing for an answer without a body", async () => {
  server.use(http.delete("*/api/books/1", () => new HttpResponse(null, { status: 204 })));

  await expect(request("/books/1", { method: "DELETE" })).resolves.toBeUndefined();
});

test("accepts an answer without a body, whatever its status", async () => {
  server.use(http.post("*/api/books", () => new HttpResponse(null, { status: 202 })));

  await expect(request("/books", { method: "POST" })).resolves.toBeUndefined();
});

test("keeps what is wrong in a refused input", async () => {
  const errors = [{ location: "body.title", message: "expected length <= 256" }];
  server.use(
    http.post("*/api/books", () =>
      HttpResponse.json(
        { title: "", status: 422, detail: "", code: "Web:InvalidInput", errors },
        { status: 422 },
      ),
    ),
  );

  await expect(request("/books", { method: "POST" })).rejects.toMatchObject({ errors });
});

test("turns a problem document into an error with its code and details", async () => {
  const problem = {
    title: "Conflict",
    status: 409,
    detail: "The catalogue has this title already.",
    code: "Books:TitleTaken",
    details: { title: "Emma" },
  };
  server.use(
    http.post("*/api/books", () =>
      HttpResponse.json(problem, {
        status: 409,
        headers: { "Content-Type": "application/problem+json" },
      }),
    ),
  );

  const error: unknown = await request("/books", { method: "POST" }).catch((e: unknown) => e);

  expect(error).toBeInstanceOf(ApiError);
  expect(error).toMatchObject({
    status: 409,
    code: "Books:TitleTaken",
    details: { title: "Emma" },
  });
  expect(leaveTo).not.toHaveBeenCalled();
});

test("gives an error that is not a problem document a code of its own", async () => {
  server.use(
    http.get("*/api/books", () => HttpResponse.html("<h1>Bad gateway</h1>", { status: 502 })),
  );

  await expect(request("/books", {})).rejects.toMatchObject({
    status: 502,
    code: "Web:UnexpectedAnswer",
  });
});

test("a 401 sends the user to the sign-in path, to come back to the same page", async () => {
  window.history.replaceState(null, "", "/books?sort=title#last");
  server.use(
    http.get("*/api/books", () =>
      HttpResponse.json(
        { title: "Unauthorized", status: 401, detail: "", code: "Security:Unauthenticated" },
        { status: 401 },
      ),
    ),
  );

  await expect(request("/books", {})).rejects.toMatchObject({ status: 401 });

  expect(leaveTo).toHaveBeenCalledExactlyOnceWith(
    "/auth/login?returnUrl=%2Fbooks%3Fsort%3Dtitle%23last",
  );
});

test("the address to sign in brings the user back, with another account if asked", () => {
  expect(signInUrl("/books?id=1&sort=title")).toBe(
    "/auth/login?returnUrl=%2Fbooks%3Fid%3D1%26sort%3Dtitle",
  );
  expect(signInUrl("/books", { selectAccount: true })).toBe(
    "/auth/login?returnUrl=%2Fbooks&selectAccount=true",
  );
});
