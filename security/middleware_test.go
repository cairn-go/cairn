package security_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/security"
)

// byHeader stands for the session: the X-User header names the user.
type byHeader struct{}

var errStoreDown = errors.New("the session store is down")

func (byHeader) Authenticate(r *http.Request) (security.User, error) {
	switch r.Header.Get("X-User") {
	case "bob":
		return bob, nil
	case "broken":
		return security.User{}, errStoreDown
	default:
		return security.User{}, nil
	}
}

// greet stands for an application service, which only receives the context.
func greet(w http.ResponseWriter, r *http.Request) {
	user, err := security.RequireUser(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	_, _ = w.Write([]byte("hello " + user.Name))
}

func fail(w http.ResponseWriter, _ *http.Request, err error) {
	http.Error(w, err.Error(), apperror.HTTPStatus(err))
}

func TestMiddlewareSetsTheUserOfTheRequest(t *testing.T) {
	tests := map[string]struct {
		header   string
		status   int
		response string
	}{
		"signed in":            {"bob", http.StatusOK, "hello Bob"},
		"anonymous":            {"", http.StatusUnauthorized, "Security:Unauthenticated: sign in to do this\n"},
		"authenticator failed": {"broken", http.StatusInternalServerError, "the session store is down\n"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
			request.Header.Set("X-User", test.header)
			response := httptest.NewRecorder()

			security.Middleware(byHeader{}, fail)(http.HandlerFunc(greet)).ServeHTTP(response, request)

			if response.Code != test.status || response.Body.String() != test.response {
				t.Errorf("got %d %q, want %d %q", response.Code, response.Body, test.status, test.response)
			}
		})
	}
}

func TestMiddlewareLetsAnonymousRequestsThrough(t *testing.T) {
	// Even when the context held a user before: only the authenticator decides.
	request := httptest.NewRequestWithContext(security.WithUser(t.Context(), lee), http.MethodGet, "/", http.NoBody)
	served := false
	open := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		served = true
		if user, ok := security.CurrentUser(r.Context()); ok {
			t.Errorf("the current user is %+v, want nobody", user)
		}
	})

	security.Middleware(byHeader{}, fail)(open).ServeHTTP(httptest.NewRecorder(), request)

	if !served {
		t.Error("the anonymous request did not reach the handler")
	}
}
