// Package shared holds what every layer of account, and the other modules, may use:
// its error codes.
package shared

// The codes of the module's errors. The front end shows them on a page of its own,
// since signing in and out are visits of a browser, not calls of the API.
const (
	// CodeEmailNotVerified is for an account whose email the identity provider has
	// not verified: it may be somebody else's.
	CodeEmailNotVerified = "Account:EmailNotVerified"
	// CodeSignInExpired is for a return from the identity provider that this browser
	// is not waiting for, or not any more.
	CodeSignInExpired = "Account:SignInExpired"
	// CodeSignInFailed is for any other failure to sign in.
	CodeSignInFailed = "Account:SignInFailed"
	// CodeSignOutFailed is for a user who is still signed in.
	CodeSignOutFailed = "Account:SignOutFailed"
	// CodeSignOutIncomplete is for a user who is signed out of here, but maybe not of
	// the identity provider.
	CodeSignOutIncomplete = "Account:SignOutIncomplete"
)
