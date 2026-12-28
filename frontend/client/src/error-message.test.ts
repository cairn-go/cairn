import { expect, test } from "vitest";
import { ApiError, errorMessage } from "./index.ts";

function problem(status: number, code: string, details?: Record<string, unknown>) {
  return new ApiError({ title: "", status, detail: "For developers.", code, details });
}

test("translates the module's codes, with their details", () => {
  const messages = {
    "Books:TitleTaken": "This title is taken.",
    "Books:TooMany": (details: Record<string, unknown>) => `At most ${String(details.max)} books.`,
  };

  expect(errorMessage(problem(409, "Books:TitleTaken"), messages)).toBe("This title is taken.");
  expect(errorMessage(problem(422, "Books:TooMany", { max: 3 }), messages)).toBe(
    "At most 3 books.",
  );
});

test("knows the codes that every module shares", () => {
  expect(errorMessage(problem(403, "Authorization:PermissionNotGranted"))).toBe(
    "You are not allowed to do this.",
  );
});

test("tells what a user can do about a refusal of the database", () => {
  expect(errorMessage(problem(409, "Entcore:Concurrency"))).toBe(
    "Someone else made a change at the same moment. Please try again.",
  );
  for (const code of ["Entcore:Duplicate", "Entcore:Reference", "Entcore:InvalidText"]) {
    expect(errorMessage(problem(409, code))).not.toMatch(/went wrong/);
  }
});

test("never shows the text meant for developers", () => {
  const generic = "Something went wrong. Please try again.";

  expect(errorMessage(problem(500, "Web:InternalServerError"))).toBe(generic);
  expect(errorMessage(problem(409, "Books:Unknown"))).toBe(generic);
  expect(errorMessage(problem(409, "constructor"))).toBe(generic);
  expect(errorMessage(new TypeError("Failed to fetch"))).toBe(generic);
});
