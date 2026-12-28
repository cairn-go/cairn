import { QueryClient } from "@tanstack/react-query";
import { ApiError } from "./api-error.ts";

const retries = 3;

/** The app's cache of server state. */
export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        // Asking again changes nothing to a refusal.
        retry: (failures, error) =>
          failures < retries && !(error instanceof ApiError && error.status < 500),
      },
    },
  });
}
