import { ApiError } from "@cairn-go/client";
import { accountCurrentUserGet } from "./api/account.ts";
import type { AccountCurrentUserDto } from "./api/model";

/** The signed-in user, with the names of the permissions they have. */
export type CurrentUser = AccountCurrentUserDto;

/**
 * Loads the signed-in user, for the app to start with. It gives nothing for an
 * anonymous visitor: the client is already sending the browser to sign in.
 */
export async function loadCurrentUser(): Promise<CurrentUser | undefined> {
  try {
    return await accountCurrentUserGet();
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return undefined;
    }
    throw error;
  }
}
