import { server } from "@cairn-go/testkit";
import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";
import { loadCurrentUser } from "../index.ts";
import { getAccountCurrentUserGetMockHandler } from "./api/account.msw.ts";

const ada = { id: "1", name: "Ada", email: "", permissions: ["Identity.Users"] };

function refuse(status: number, code: string) {
  return http.get("*/api/account/current-user", () =>
    HttpResponse.json({ title: "", status, detail: "", code }, { status }),
  );
}

test("loads the current user", async () => {
  server.use(getAccountCurrentUserGetMockHandler(ada));

  await expect(loadCurrentUser()).resolves.toEqual(ada);
});

test("an anonymous visitor is nobody, and not an error", async () => {
  server.use(refuse(401, "Security:Unauthenticated"));

  await expect(loadCurrentUser()).resolves.toBeUndefined();
});

test("any other failure is an error", async () => {
  server.use(refuse(500, "Web:InternalServerError"));

  await expect(loadCurrentUser()).rejects.toMatchObject({ status: 500 });
});
