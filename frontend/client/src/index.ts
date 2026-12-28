import type { ApiError } from "./api-error.ts";

export { ApiError, type InputError, type Problem } from "./api-error.ts";
export { leaveTo } from "./browser.ts";
export { errorMessage, type ErrorMessages } from "./error-message.ts";
export { inputMessage } from "./input-message.ts";
export { createQueryClient } from "./query-client.ts";
export { apiUrl, request, signInUrl } from "./request.ts";

/** The type of the errors in the clients that Orval generates. */
// eslint-disable-next-line @typescript-eslint/no-unused-vars -- Orval gives the type of the body
export type ErrorType<_Body> = ApiError;

/**
 * For Orval alone, which only uses `ErrorType` if it finds its declaration in the text of this
 * very file, comments aside. Once compiled, the file has no types, and still has this text.
 */
export const orvalDeclarations = "export type ErrorType";
