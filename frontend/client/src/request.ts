import { readError } from "./api-error.ts";
import { leaveTo } from "./browser.ts";

/** Where the host serves the API, on the origin of the pages. The OpenAPI paths start after it. */
const basePath = "/api";

/** Where the host starts the sign-in; it returns the user to `returnUrl`. */
const signInPath = "/auth/login";

/** The address of an operation, for what is not a call, such as an image's `src`. */
export function apiUrl(path: string): string {
  return basePath + path;
}

/**
 * The address where a page that is open to everyone offers to sign in. The user then
 * comes back to `returnUrl`, a path of the app. With `selectAccount`, they choose the
 * account again even when the identity provider still knows them.
 */
export function signInUrl(returnUrl: string, { selectAccount = false } = {}): string {
  const parameters = new URLSearchParams({ returnUrl });
  if (selectAccount) {
    parameters.set("selectAccount", "true");
  }
  return `${signInPath}?${parameters.toString()}`;
}

/**
 * Calls the API: the one function under every client that Orval generates. The
 * browser sends the session cookie. It throws an {@link ApiError}, and without a
 * session it also sends the user to sign in.
 */
export async function request<Body>(path: string, options: RequestInit): Promise<Body> {
  const response = await fetch(apiUrl(path), { ...options, credentials: "same-origin" });
  if (!response.ok) {
    if (response.status === 401) {
      signIn();
    }
    throw await readError(response);
  }
  const text = await response.text();
  return (text === "" ? undefined : JSON.parse(text)) as Body;
}

function signIn(): void {
  const { pathname, search, hash } = window.location;
  leaveTo(signInUrl(pathname + search + hash));
}
