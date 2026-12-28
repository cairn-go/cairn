import { useQueryClient } from "@tanstack/react-query";
import {
  getIdentityRolesGetListQueryKey,
  getIdentityUsersGetAssignableRolesQueryKey,
  getIdentityUsersGetListQueryKey,
} from "./api/identity.ts";

/**
 * Returns what a change of a role, or of a user's roles, calls to have the lists
 * read again: users show their roles' names, and what may be assigned depends on
 * the caller's own roles.
 */
export function useRefresh() {
  const queryClient = useQueryClient();
  return () =>
    Promise.all(
      [
        getIdentityRolesGetListQueryKey(),
        getIdentityUsersGetListQueryKey(),
        getIdentityUsersGetAssignableRolesQueryKey(),
      ].map((queryKey) => queryClient.invalidateQueries({ queryKey })),
    );
}
