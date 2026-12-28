/** The module's error codes, from its `shared` layer. */
export const errorMessages: Readonly<Record<string, string>> = {
  "Account:EmailNotVerified":
    "The email of your account is not verified. Verify it, then sign in again.",
  "Account:SignInExpired": "This sign-in is no longer valid. Please sign in again.",
  "Account:SignInFailed": "Signing in failed. Please try again.",
  "Account:SignOutFailed": "Signing out failed: you are still signed in. Please try again.",
  "Account:SignOutIncomplete":
    "You are signed out of this application, but maybe not of your account. On a shared computer, close the browser.",
};
