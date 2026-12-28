package security

import "net/http"

// An Authenticator finds who makes a request, from its session for instance.
type Authenticator interface {
	// Authenticate returns the user of r, or the zero User when r is anonymous,
	// an expired session included. An error means that it could not tell.
	Authenticate(r *http.Request) (User, error)
}

// Middleware sets the current user of each request to the one authenticator
// finds. Anonymous requests go through: refusing them is up to [RequireUser].
// When authenticator fails, fail answers the request with the error and the next
// handler does not run.
func Middleware(
	authenticator Authenticator, fail func(w http.ResponseWriter, r *http.Request, err error),
) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, err := authenticator.Authenticate(r)
			if err != nil {
				fail(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), user)))
		})
	}
}
