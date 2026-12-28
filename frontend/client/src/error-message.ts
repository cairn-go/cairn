import { ApiError } from "./api-error.ts";

/** Translations of error codes: a text, or a function of the error's details. */
export type ErrorMessages = Record<string, string | ((details: Record<string, unknown>) => string)>;

/** The codes of Cairn's packages, which any module may answer. */
const sharedMessages: ErrorMessages = {
  "Authorization:PermissionNotGranted": "You are not allowed to do this.",
  "Entcore:Concurrency": "Someone else made a change at the same moment. Please try again.",
  "Entcore:Duplicate": "This value is already taken.",
  "Entcore:InvalidText": "A text has a character that is not allowed.",
  "Entcore:Reference": "This refers to something that no longer exists, or that is still in use.",
  "Security:Unauthenticated": "Please sign in.",
  "Validation:InvalidFormat": "A value does not have the expected format.",
  "Validation:Required": "A required value is missing.",
  "Validation:TooLong": "A value is too long.",
  "Web:InvalidInput": "Some of the values are not valid.",
  "Web:RequestEntityTooLarge": "The file is too large.",
};

const unexpectedMessage = "Something went wrong. Please try again.";

/** What the user reads for an error: the module's translation of its code, or a shared one. */
export function errorMessage(error: unknown, messages: ErrorMessages = {}): string {
  if (!(error instanceof ApiError)) {
    return unexpectedMessage;
  }
  for (const translations of [messages, sharedMessages]) {
    if (Object.hasOwn(translations, error.code)) {
      const message = translations[error.code];
      return typeof message === "function"
        ? message(error.details)
        : (message ?? unexpectedMessage);
    }
  }
  return unexpectedMessage;
}
