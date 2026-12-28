package web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/web"
	books "github.com/cairn-go/cairn/web/testdata/modules/books/contracts"
	loans "github.com/cairn-go/cairn/web/testdata/modules/loans/contracts"
	permissions "github.com/cairn-go/cairn/web/testdata/modules/permission-management/contracts"
	otherbooks "github.com/cairn-go/cairn/web/testdata/other/modules/books/contracts"
)

var config = web.Config{Title: "Library", Version: "v1"}

// declared is a module that declares what a test gives it.
type declared module.Descriptor

func (d declared) Descriptor() module.Descriptor { return module.Descriptor(d) }

type (
	bookPage struct {
		Body ddd.PagedResultDto[books.ItemDto]
	}
	loanPage struct {
		Body ddd.PagedResultDto[loans.ItemDto]
	}
	createInput struct {
		Body books.CreateItemDto
	}
	idInput struct {
		ID uuid.UUID `path:"id"`
	}
	updateInput struct {
		ID   uuid.UUID `path:"id"`
		Body books.CreateItemDto
	}
	uploadInput struct {
		RawBody multipart.Form
	}
)

// library is two modules that use the same names for their operations and DTOs.
func library() (booksModule, loansModule declared) {
	booksModule = declared{Name: "books", Routes: func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "list", Method: http.MethodGet, Path: ""},
			func(context.Context, *struct{}) (*bookPage, error) {
				return &bookPage{Body: ddd.NewPagedResultDto(1, []books.ItemDto{{Title: "Emma"}})}, nil
			})
		huma.Register(api, huma.Operation{OperationID: "create", Method: http.MethodPost, Path: ""},
			func(context.Context, *createInput) (*struct{}, error) { return nil, nil })
		huma.Register(api, huma.Operation{OperationID: "update", Method: http.MethodPut, Path: "/{id}"},
			func(context.Context, *updateInput) (*struct{}, error) { return nil, nil })
		huma.Register(api, huma.Operation{OperationID: "delete", Method: http.MethodDelete, Path: "/{id}"},
			func(context.Context, *idInput) (*struct{}, error) { return nil, nil })
	}}
	loansModule = declared{Name: "loans", Routes: func(api huma.API) {
		// "/" is the prefix itself too, never everything below it.
		huma.Register(api, huma.Operation{OperationID: "list", Method: http.MethodGet, Path: "/"},
			func(context.Context, *struct{}) (*loanPage, error) {
				return &loanPage{Body: ddd.NewPagedResultDto(1, []loans.ItemDto{{Borrower: "Jane"}})}, nil
			})
	}}
	return booksModule, loansModule
}

func TestRoutesAreServedUnderTheModulesPrefix(t *testing.T) {
	t.Parallel()
	host := serve(t, library)

	for path, want := range map[string]string{
		"/api/books": `{"totalCount":1,"items":[{"title":"Emma"}]}`,
		"/api/loans": `{"totalCount":1,"items":[{"borrower":"Jane"}]}`,
	} {
		response := call(t, host, http.MethodGet, path, "")
		if got := strings.TrimSpace(response.Body.String()); response.Code != http.StatusOK || got != want {
			t.Errorf("GET %s answered %d %s, want 200 %s", path, response.Code, got, want)
		}
	}
	for _, path := range []string{"/books", "/api/list", "/api/loans/unknown"} {
		if response := call(t, host, http.MethodGet, path, ""); response.Code != http.StatusNotFound {
			t.Errorf("GET %s answered %d, want 404", path, response.Code)
		}
	}
}

func TestOperationReturningNothingAnswers204(t *testing.T) {
	t.Parallel()
	response := call(t, serve(t, library), http.MethodDelete, "/api/books/"+uuid.NewV7().String(), "")
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Errorf("answered %d %q, want an empty 204", response.Code, response.Body)
	}
}

// document is what the tests read of an OpenAPI document.
type document struct {
	OpenAPI string
	Info    struct{ Title, Version string }
	Servers []struct{ URL string }
	Paths   map[string]map[string]struct {
		OperationID string
		Tags        []string
		Responses   map[string]struct {
			Content map[string]struct{ Schema map[string]any }
		}
	}
	Components struct {
		Schemas map[string]any
	}
}

func TestDocumentDescribesEveryModule(t *testing.T) {
	t.Parallel()
	host := serve(t, library)

	response := call(t, host, http.MethodGet, "/api/openapi.json", "")
	if response.Code != http.StatusOK {
		t.Fatalf("the document answered %d", response.Code)
	}
	got := parse(t, response.Body.Bytes())

	if !strings.HasPrefix(got.OpenAPI, "3.1") || got.Info.Title != "Library" || got.Info.Version != "v1" {
		t.Errorf("the document is OpenAPI %q of %+v", got.OpenAPI, got.Info)
	}
	if len(got.Servers) != 1 || got.Servers[0].URL != "/api" {
		t.Errorf("servers are %+v, want /api", got.Servers)
	}
	operations := map[string]string{}
	for path, item := range got.Paths {
		for method, operation := range item {
			operations[method+" "+path] = operation.OperationID + " " + strings.Join(operation.Tags, ",")
			if ref := operation.Responses["default"].Content["application/problem+json"].Schema["$ref"]; ref != "#/components/schemas/ProblemError" {
				t.Errorf("%s %s documents its errors as %v", method, path, ref)
			}
		}
	}
	wantOperations := map[string]string{
		"get /books":         "books-list books",
		"post /books":        "books-create books",
		"put /books/{id}":    "books-update books",
		"delete /books/{id}": "books-delete books",
		"get /loans":         "loans-list loans",
	}
	if diff := cmp.Diff(wantOperations, operations); diff != "" {
		t.Errorf("operations (-want +got):\n%s", diff)
	}
	for _, name := range []string{
		"Books.ItemDto", "Books.CreateItemDto", "PagedResultDto-Books.ItemDto",
		"Loans.ItemDto", "PagedResultDto-Loans.ItemDto",
	} {
		if got.Components.Schemas[name] == nil {
			t.Errorf("no schema %s", name)
		}
	}
}

func TestDocumentationPageIsServed(t *testing.T) {
	t.Parallel()
	response := call(t, serve(t, library), http.MethodGet, "/api/docs", "")
	if response.Code != http.StatusOK || !strings.HasPrefix(response.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(response.Body.String(), "/api/openapi") {
		t.Errorf("answered %d %s: %s", response.Code, response.Header().Get("Content-Type"), response.Body)
	}
}

func TestModuleDocumentIsItsPartOfTheWhole(t *testing.T) {
	t.Parallel()
	whole := parse(t, call(t, serve(t, library), http.MethodGet, "/api/openapi.json", "").Body.Bytes())
	_, loansModule := library()

	content, err := web.ModuleDocument(config, loansModule.Descriptor())
	if err != nil {
		t.Fatalf("ModuleDocument: %v", err)
	}
	got := parse(t, content)

	want := whole
	want.Paths = only(whole.Paths, "/loans")
	want.Components.Schemas = only(whole.Components.Schemas, "Loans.ItemDto", "PagedResultDto-Loans.ItemDto", "ProblemError", "InputError")
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("the module's document (-want +got):\n%s", diff)
	}
}

func TestSchemaNamesCarryTheModulesFolder(t *testing.T) {
	t.Parallel()
	content, err := web.ModuleDocument(config, module.Descriptor{Name: "permission-management", Routes: returning[permissions.GrantDto]("grants")})
	if err != nil {
		t.Fatalf("ModuleDocument: %v", err)
	}
	if schemas := parse(t, content).Components.Schemas; schemas["PermissionManagement.GrantDto"] == nil {
		t.Errorf("schemas are %v, want PermissionManagement.GrantDto among them", schemas)
	}
}

func TestTwoDTOsOfOneSchemaNameStopTheHost(t *testing.T) {
	t.Parallel()
	defer func() {
		if text := fmt.Sprint(recover()); !strings.Contains(text, "Books.ItemDto") {
			t.Errorf("registration panicked with %q, want the schema's name", text)
		}
	}()
	serveModules(t,
		declared{Name: "books", Routes: returning[books.ItemDto]("one")},
		declared{Name: "other-books", Routes: returning[otherbooks.ItemDto]("one")})
}

// Run with -race, it fails if two first requests write the document together.
func TestDocumentCanBeReadAtTheSameTime(t *testing.T) {
	t.Parallel()
	host := serve(t, library)
	var readers sync.WaitGroup
	for _, name := range []string{"openapi.json", "openapi.yaml", "openapi-3.0.json", "openapi-3.0.yaml"} {
		for range 2 {
			readers.Go(func() {
				if response := call(t, host, http.MethodGet, "/api/"+name, ""); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "books-list") {
					t.Errorf("%s answered %d: %s", name, response.Code, response.Body)
				}
			})
		}
	}
	readers.Wait()
}

func TestModuleWithoutRoutesHasAnEmptyDocument(t *testing.T) {
	t.Parallel()
	content, err := web.ModuleDocument(config, module.Descriptor{Name: "empty"})
	if err != nil {
		t.Fatalf("ModuleDocument: %v", err)
	}
	if got := parse(t, content); got.OpenAPI == "" || len(got.Paths) != 0 {
		t.Errorf("got %s", content)
	}
}

func TestApplicationErrorIsAProblem(t *testing.T) {
	t.Parallel()
	for kind, status := range map[apperror.Kind]int{
		apperror.NotFound:        http.StatusNotFound,
		apperror.Validation:      http.StatusUnprocessableEntity,
		apperror.Unauthenticated: http.StatusUnauthorized,
		apperror.Forbidden:       http.StatusForbidden,
		apperror.Conflict:        http.StatusConflict,
		apperror.Business:        http.StatusUnprocessableEntity,
	} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			err := apperror.New(kind, "Books:Refused", "The book is refused.").With("field", "title").Wrap(errors.New("secret cause"))

			response := call(t, failing(t, fmt.Errorf("secret context: %w", err)), http.MethodGet, "/api/books", "")

			checkProblem(t, response, map[string]any{
				"title":   http.StatusText(status),
				"status":  float64(status),
				"detail":  "The book is refused.",
				"code":    "Books:Refused",
				"details": map[string]any{"field": "title"},
			})
		})
	}
}

func TestUnexpectedErrorKeepsItsTextOnTheServer(t *testing.T) {
	t.Parallel()
	response := call(t, failing(t, errors.New("secret password")), http.MethodGet, "/api/books", "")
	checkProblem(t, response, map[string]any{
		"title":  "Internal Server Error",
		"status": float64(http.StatusInternalServerError),
		"detail": "An unexpected error occurred.",
		"code":   "Web:InternalServerError",
	})
}

// It replaces the default logger, so it does not run beside other tests.
func TestErrorsAreLoggedOnce(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	for name, test := range map[string]struct {
		err  error
		want map[string]any
	}{
		"unexpected": {
			errors.New("connection lost"),
			map[string]any{"level": "ERROR", "code": "Web:InternalServerError", "error": "connection lost"},
		},
		"application": {
			apperror.New(apperror.Conflict, "Books:NameTaken", "The name is taken.").Wrap(errors.New("unique violation")),
			map[string]any{"level": "INFO", "code": "Books:NameTaken", "error": "Books:NameTaken: The name is taken.: unique violation"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			logged.Reset()
			call(t, failing(t, test.err), http.MethodGet, "/api/books?token=secret", "")

			var got map[string]any
			if err := json.Unmarshal(logged.Bytes(), &got); err != nil {
				t.Fatalf("the log is not one record: %v: %s", err, &logged)
			}
			test.want["method"], test.want["route"] = http.MethodGet, "/books"
			for attribute, want := range test.want {
				if got[attribute] != want {
					t.Errorf("%s is %v, want %v", attribute, got[attribute], want)
				}
			}
			if strings.Contains(logged.String(), "secret") {
				t.Errorf("the log holds the query: %s", &logged)
			}
		})
	}

	t.Run("before the routes", func(t *testing.T) {
		logged.Reset()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/books?token=secret", http.NoBody)
		// As in a host that serves something beside the API: its mux sets a pattern,
		// which is not a route.
		outer := http.NewServeMux()
		outer.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			web.WriteError(w, r, errors.New("the session store is down"))
		})
		outer.ServeHTTP(httptest.NewRecorder(), request)
		text := logged.String()
		if !strings.Contains(text, "the session store is down") || strings.Contains(text, "secret") || strings.Contains(text, "route") {
			t.Errorf("logged %q, want the error, without the URL nor an empty route", text)
		}
	})

	t.Run("application error beside refused input", func(t *testing.T) {
		logged.Reset()
		call(t, periods(t), http.MethodGet, "/api/loans?from=secret&to=-1", "")
		if text := logged.String(); !strings.Contains(text, "Loans:NegativePeriod") || strings.Contains(text, "secret") {
			t.Errorf("logged %q, want the application error without the refused value", text)
		}
	})

	t.Run("refused input", func(t *testing.T) {
		logged.Reset()
		call(t, serve(t, library), http.MethodPost, "/api/books", `{"title":"a secret title"}`)
		if text := logged.String(); !strings.Contains(text, "Web:InvalidInput") || strings.Contains(text, "secret") {
			t.Errorf("logged %q, want the code without the refused value", text)
		}
	})
}

func TestRefusedInputIsAProblemWithoutItsValue(t *testing.T) {
	t.Parallel()
	host := serve(t, library)
	for name, test := range map[string]struct {
		method, path, body string
		want               []any
	}{
		"too long": {
			http.MethodPost, "/api/books", `{"title":"zzzzzzzzzzzzzzz"}`,
			[]any{map[string]any{"location": "body.title", "message": "expected length <= 10"}},
		},
		"wrong format": {
			http.MethodPost, "/api/books", `{"title":"Emma","website":"http://zzz:zzz"}`,
			[]any{map[string]any{"location": "body.website", "message": "expected string to be RFC 3986 uri"}},
		},
		"wrong id": {
			http.MethodDelete, "/api/books/zzz", "",
			[]any{map[string]any{"location": "path.id", "message": "invalid value"}},
		},
		"malformed": {
			http.MethodPost, "/api/books", `{"title": zzz}`,
			[]any{map[string]any{"location": "body", "message": "malformed"}},
		},
		"wrong id and malformed": {
			http.MethodPut, "/api/books/zzz", `{"title": zzz}`,
			[]any{
				map[string]any{"location": "path.id", "message": "invalid value"},
				map[string]any{"location": "body", "message": "malformed"},
			},
		},
		"missing": {http.MethodPost, "/api/books", "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			response := call(t, host, test.method, test.path, test.body)

			if strings.Contains(response.Body.String(), "zz") {
				t.Errorf("the refused value is echoed: %s", response.Body)
			}
			got := readProblem(t, response)
			if response.Code != http.StatusUnprocessableEntity || got["status"] != float64(http.StatusUnprocessableEntity) || got["code"] != "Web:InvalidInput" {
				t.Errorf("answered %d %v, want 422 with Web:InvalidInput", response.Code, got)
			}
			if test.want != nil {
				if diff := cmp.Diff(test.want, got["errors"]); diff != "" {
					t.Errorf("errors (-want +got):\n%s", diff)
				}
			}
		})
	}
}

// period is an input whose fields are checked together.
type period struct {
	From int `query:"from"`
	To   int `query:"to"`
}

func (p *period) Resolve(huma.Context) []error {
	if p.To < 0 {
		return []error{apperror.New(apperror.Validation, "Loans:NegativePeriod", "The period is negative.")}
	}
	if p.To < p.From {
		return []error{&huma.ErrorDetail{Message: "expected to be after from", Location: "query.to", Value: p.To}}
	}
	return nil
}

// periods serves GET /api/loans, which takes a period.
func periods(t *testing.T) http.Handler {
	t.Helper()
	return serveModules(t, declared{Name: "loans", Routes: func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "count", Method: http.MethodGet, Path: ""},
			func(context.Context, *period) (*struct{}, error) { return nil, nil })
	}})
}

func TestResolverRefusesInputLikeAnyOther(t *testing.T) {
	t.Parallel()
	host := periods(t)

	checkProblem(t, call(t, host, http.MethodGet, "/api/loans?from=5&to=2", ""), map[string]any{
		"title":  "Unprocessable Entity",
		"status": float64(http.StatusUnprocessableEntity),
		"detail": "validation failed",
		"code":   "Web:InvalidInput",
		"errors": []any{map[string]any{"location": "query.to", "message": "expected to be after from"}},
	})
	checkProblem(t, call(t, host, http.MethodGet, "/api/loans?to=-1", ""), map[string]any{
		"title":  "Unprocessable Entity",
		"status": float64(http.StatusUnprocessableEntity),
		"detail": "The period is negative.",
		"code":   "Loans:NegativePeriod",
	})
}

func TestMiddlewaresAnswerErrorsTheSameWay(t *testing.T) {
	t.Parallel()
	refused := apperror.New(apperror.Forbidden, "Books:Closed", "The library is closed.")
	want := map[string]any{
		"title": "Forbidden", "status": float64(http.StatusForbidden), "detail": "The library is closed.", "code": "Books:Closed",
	}

	t.Run("around the host", func(t *testing.T) {
		t.Parallel()
		host := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { web.WriteError(w, r, fmt.Errorf("check: %w", refused)) })
		checkProblem(t, call(t, host, http.MethodGet, "/api/books", ""), want)
	})
	t.Run("on an operation", func(t *testing.T) {
		t.Parallel()
		checkProblem(t, call(t, refusing(t, refused), http.MethodGet, "/api/books", ""), want)
	})

	unexpected := errors.New("secret")
	wantUnexpected := map[string]any{
		"title": "Internal Server Error", "status": float64(http.StatusInternalServerError),
		"detail": "An unexpected error occurred.", "code": "Web:InternalServerError",
	}
	t.Run("unexpected, around the host", func(t *testing.T) {
		t.Parallel()
		host := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { web.WriteError(w, r, unexpected) })
		checkProblem(t, call(t, host, http.MethodGet, "/api/books", ""), wantUnexpected)
	})
	t.Run("unexpected, on an operation", func(t *testing.T) {
		t.Parallel()
		checkProblem(t, call(t, refusing(t, unexpected), http.MethodGet, "/api/books", ""), wantUnexpected)
	})
}

// refusing serves GET /api/books, whose middleware answers with err.
func refusing(t *testing.T, err error) http.Handler {
	t.Helper()
	return serveModules(t, declared{Name: "books", Routes: func(api huma.API) {
		refuse := func(ctx huma.Context, _ func(huma.Context)) {
			if err := huma.WriteErr(api, ctx, http.StatusInternalServerError, "", err); err != nil {
				t.Errorf("WriteErr: %v", err)
			}
		}
		huma.Register(api, huma.Operation{OperationID: "list", Method: http.MethodGet, Path: "", Middlewares: huma.Middlewares{refuse}},
			func(context.Context, *struct{}) (*bookPage, error) { return nil, errors.New("the operation ran") })
	}})
}

func TestUploadHasALimit(t *testing.T) {
	t.Parallel()
	upload := func(limit int64) declared {
		return declared{Name: "books", Routes: func(api huma.API) {
			huma.Register(api, huma.Operation{OperationID: "upload", Method: http.MethodPost, Path: "/cover", MaxBodyBytes: limit},
				func(context.Context, *uploadInput) (*struct{}, error) { return nil, nil })
		}}
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("name", strings.Repeat("x", 2000)); err != nil {
		t.Fatalf("write the form: %v", err)
	}
	if err := form.Close(); err != nil {
		t.Fatalf("close the form: %v", err)
	}
	send := func(host http.Handler) *httptest.ResponseRecorder {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/books/cover", bytes.NewReader(body.Bytes()))
		request.Header.Set("Content-Type", form.FormDataContentType())
		recorder := httptest.NewRecorder()
		host.ServeHTTP(recorder, request)
		return recorder
	}

	if response := send(serveModules(t, upload(10_000))); response.Code != http.StatusNoContent {
		t.Errorf("an upload under the limit answered %d: %s", response.Code, response.Body)
	}
	response := send(serveModules(t, upload(1000)))
	if got := readProblem(t, response); response.Code != http.StatusRequestEntityTooLarge || got["code"] != "Web:RequestEntityTooLarge" {
		t.Errorf("an upload over the limit answered %d %v", response.Code, got)
	}

	for _, limit := range []int64{0, -1} {
		func() {
			defer func() {
				if text := fmt.Sprint(recover()); !strings.Contains(text, "/books/cover") {
					t.Errorf("with the limit %d, registration panicked with %q, want the route", limit, text)
				}
			}()
			serveModules(t, upload(limit))
		}()
	}
}

// returning registers a route that returns a DTO.
func returning[T any](path string) func(huma.API) {
	type output struct {
		Body T
	}
	return func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "get", Method: http.MethodGet, Path: "/" + path},
			func(context.Context, *struct{}) (*output, error) { return new(output), nil })
	}
}

func serve(t *testing.T, modules func() (first, second declared)) http.Handler {
	t.Helper()
	first, second := modules()
	return serveModules(t, first, second)
}

func serveModules(t *testing.T, modules ...module.Module) http.Handler {
	t.Helper()
	app, err := module.Compose(modules...)
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	mux := http.NewServeMux()
	web.RegisterModules(mux, config, app)
	return mux
}

// failing serves GET /api/books, which fails with err.
func failing(t *testing.T, err error) http.Handler {
	t.Helper()
	return serveModules(t, declared{Name: "books", Routes: func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "list", Method: http.MethodGet, Path: ""},
			func(context.Context, *struct{}) (*bookPage, error) { return nil, err })
	}})
}

func call(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func parse(t *testing.T, content []byte) document {
	t.Helper()
	var parsed document
	if err := json.Unmarshal(content, &parsed); err != nil {
		t.Fatalf("read the document: %v", err)
	}
	return parsed
}

func readProblem(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if got := response.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("content type is %q, want application/problem+json", got)
	}
	var problem map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatalf("read the problem: %v: %s", err, response.Body)
	}
	return problem
}

func checkProblem(t *testing.T, response *httptest.ResponseRecorder, want map[string]any) {
	t.Helper()
	got := readProblem(t, response)
	if float64(response.Code) != want["status"] {
		t.Errorf("answered %d, want %v", response.Code, want["status"])
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("problem (-want +got):\n%s", diff)
	}
}

// only returns the entries of m with these keys.
func only[V any](m map[string]V, keys ...string) map[string]V {
	kept := map[string]V{}
	for key, value := range m {
		if slices.Contains(keys, key) {
			kept[key] = value
		}
	}
	return kept
}
