import { expect, test } from "vitest";
import * as zod from "zod";
import { inputMessage } from "./index.ts";

function messageFor(schema: zod.ZodType, value: unknown) {
  return schema.safeParse(value, { error: inputMessage }).error?.issues[0]?.message;
}

test("says what a refused value should be", () => {
  expect(messageFor(zod.string().min(1).max(256), "")).toBe("This field is required.");
  expect(messageFor(zod.string(), undefined)).toBe("This field is required.");
  expect(messageFor(zod.string().min(8), "short")).toBe("At least 8 characters.");
  expect(messageFor(zod.string().max(3), "Emma")).toBe("At most 3 characters.");
  expect(messageFor(zod.email(), "emma")).toBe("This is not an email address.");
  expect(messageFor(zod.email(), "")).toBe("This field is required.");
  expect(messageFor(zod.uuid(), "")).toBe("This field is required.");
  expect(messageFor(zod.uuid(), "1")).toBe("This value is not valid.");
  expect(messageFor(zod.number().max(3), 4)).toBe("This value is not valid.");
});
