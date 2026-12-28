import { QueryObserver } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { ApiError, createQueryClient } from "./index.ts";

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

test.each([
  { status: 403, calls: 1 },
  { status: 503, calls: 4 },
])("an answer $status is asked for $calls times", async ({ status, calls }) => {
  const queryFn = vi.fn(() =>
    Promise.reject(new ApiError({ title: "", status, detail: "", code: "Books:Refused" })),
  );
  const observer = new QueryObserver(createQueryClient(), { queryKey: ["books"], queryFn });
  const unsubscribe = observer.subscribe(() => undefined);

  await vi.runAllTimersAsync();

  expect(observer.getCurrentResult().isError).toBe(true);
  expect(queryFn).toHaveBeenCalledTimes(calls);
  unsubscribe();
});
