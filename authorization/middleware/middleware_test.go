package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/cairn-go/cairn/authorization/middleware"
	"github.com/cairn-go/cairn/security"
)

var (
	bob = security.User{ID: uuid.MustParse("0198c5a2-0000-7000-8000-000000000001"), Name: "Bob"}
	lee = security.User{ID: uuid.MustParse("0198c5a2-0000-7000-8000-000000000002"), Name: "Lee"}
	// The store fails when asked about Mia.
	mia = security.User{ID: uuid.MustParse("0198c5a2-0000-7000-8000-000000000003"), Name: "Mia"}
)

// onlyBob stands for permission-management: Bob may update books.
type onlyBob struct{}

func (onlyBob) IsGranted(ctx context.Context, name string) (bool, error) {
	user, _ := security.CurrentUser(ctx)
	if user == mia {
		return false, errors.New("the store is down")
	}
	return user == bob && name == "Library.Books.Update", nil
}

type renameInput struct {
	Body struct {
		Name string `json:"name" minLength:"1"`
	}
}

func TestRequirePermissionGuardsAnOperation(t *testing.T) {
	const valid, invalid = `{"name":"Emma"}`, `{"name":""}`
	tests := map[string]struct {
		user   security.User
		body   string
		status int
		code   string // in the body of a refusal
	}{
		"granted":                        {bob, valid, http.StatusNoContent, ""},
		"granted, with an invalid input": {bob, invalid, http.StatusUnprocessableEntity, ""},
		"not granted":                    {lee, valid, http.StatusForbidden, "Authorization:PermissionNotGranted"},
		// Who may not call does not learn what the input should be.
		"not granted, with an invalid input": {lee, invalid, http.StatusForbidden, "Authorization:PermissionNotGranted"},
		"anonymous":                          {security.User{}, valid, http.StatusUnauthorized, "Security:Unauthenticated"},
		"the checker fails":                  {mia, valid, http.StatusInternalServerError, ""},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			api := humago.New(mux, huma.DefaultConfig("Library", "1.0.0"))
			renamed := false
			huma.Register(api, huma.Operation{
				Method: http.MethodPut, Path: "/book", OperationID: "rename-book",
				Middlewares: huma.Middlewares{middleware.RequirePermission(api, onlyBob{}, "Library.Books.Update")},
			}, func(context.Context, *renameInput) (*struct{}, error) {
				renamed = true
				return nil, nil
			})
			request := httptest.NewRequestWithContext(security.WithUser(t.Context(), test.user), http.MethodPut, "/book", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()

			mux.ServeHTTP(response, request)

			if response.Code != test.status || !strings.Contains(response.Body.String(), test.code) {
				t.Errorf("got %d %s, want %d with %q", response.Code, response.Body, test.status, test.code)
			}
			if want := test.status == http.StatusNoContent; renamed != want {
				t.Errorf("the operation ran: %t, want %t", renamed, want)
			}
		})
	}
}
