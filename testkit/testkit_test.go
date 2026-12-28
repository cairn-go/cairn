package testkit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books"
	bookscontracts "github.com/cairn-go/cairn/entcore/testdata/modules/books/contracts"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/testkit"
	"github.com/cairn-go/cairn/web"
)

var postgres testkit.Postgres

func TestMain(m *testing.M) { os.Exit(postgres.Run(m)) }

var (
	alice = security.User{ID: uuid.MustParse("0197a000-0000-7000-8000-00000000000a"), Name: "Alice"}
	bob   = security.User{ID: uuid.MustParse("0197a000-0000-7000-8000-00000000000b"), Name: "Bob"}
)

// An app is a host of two modules: books, of entcore, and library, which serves
// the contract of books over HTTP.
type app struct {
	*testkit.Host
	books    bookscontracts.BookAppService
	library  *library
	registry *authorization.Registry
}

func newApp(t *testing.T) *app {
	t.Helper()
	a := &app{}
	a.Host = testkit.NewHost(t, &postgres, func(services testkit.Services) ([]module.Module, error) {
		catalogue, err := books.New(books.Config{
			DB: services.DB, UnitOfWork: services.UnitOfWork, Now: time.Now, FirstBook: "The first book",
		})
		if err != nil {
			return nil, err
		}
		a.books, a.registry = catalogue.Books(), services.Permissions
		a.library = &library{books: a.books, checker: services.Checker}
		return []module.Module{catalogue, a.library}, nil
	})
	return a
}

func add(t *testing.T, client *testkit.Client, name string) *testkit.Response {
	t.Helper()
	return client.Do(t, http.MethodPost, "/api/library/books", bookDto{Name: name})
}

func wantBooks(t *testing.T, a *app, want ...bookDto) {
	t.Helper()
	var got []bookDto
	a.As(bob).Do(t, http.MethodGet, "/api/library/books", nil).Want(t, http.StatusOK, &got)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("the books differ (-want +got):\n%s", diff)
	}
}

var firstBook = bookDto{Name: "The first book"}

func TestAHostServesItsModulesOnItsOwnDatabase(t *testing.T) {
	t.Parallel()
	a, other := newApp(t), newApp(t)

	var created bookDto
	add(t, a.As(alice), "Dune").Want(t, http.StatusCreated, &created)

	want := bookDto{Name: "Dune", CreatedBy: alice.ID}
	if created != want {
		t.Errorf("the answer is %v, want %v", created, want)
	}
	wantBooks(t, a, want, firstBook)
	wantBooks(t, other, firstBook)
}

func TestEachRequestHasTheUserOfItsClient(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	users, responses := make([]security.User, 10), make([]*testkit.Response, 10)
	var requests sync.WaitGroup
	for i := range users {
		users[i] = security.User{ID: uuid.NewV7()}
		requests.Go(func() { responses[i] = add(t, a.As(users[i]), fmt.Sprintf("Volume %d", i)) })
	}
	requests.Wait()
	for i, response := range responses {
		var created bookDto
		response.Want(t, http.StatusCreated, &created)
		if created.CreatedBy != users[i].ID {
			t.Errorf("the book is by %v, want %v", created.CreatedBy, users[i].ID)
		}
	}

	add(t, a.Client, "Dune").WantProblem(t, http.StatusUnauthorized, security.CodeUnauthenticated)
	add(t, a.As(alice).As(security.User{}), "Dune").WantProblem(t, http.StatusUnauthorized, security.CodeUnauthenticated)
}

func TestATestSwitchesBetweenGrantingEverythingAndRealChecks(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	add(t, a.As(alice), "Dune").Want(t, http.StatusCreated, nil)

	a.Checker.Use(grants{registry: a.registry, names: map[uuid.UUID][]string{
		alice.ID: {permissionBooks, permissionAdd},
		bob.ID:   {permissionAdd}, // without its parent
	}})
	add(t, a.As(alice), "Emma").Want(t, http.StatusCreated, nil)
	problem := add(t, a.As(bob), "Persuasion").
		WantProblem(t, http.StatusForbidden, authorization.CodePermissionNotGranted)
	if got := problem.Details["permission"]; got != permissionAdd {
		t.Errorf("the missing permission is %v, want %s", got, permissionAdd)
	}

	a.Checker.GrantEverything()
	add(t, a.As(bob), "Persuasion").Want(t, http.StatusCreated, nil)
}

func TestTheCheckerThatGrantsEverythingGrantsNothingToAnAnonymousCaller(t *testing.T) {
	t.Parallel()
	var checker testkit.Checker
	for want, ctx := range map[bool]context.Context{
		true:  security.WithUser(t.Context(), alice),
		false: t.Context(),
	} {
		if got, err := checker.IsGranted(ctx, permissionAdd); got != want || err != nil {
			t.Errorf("IsGranted is %t, %v, want %t", got, err, want)
		}
	}
}

func TestSeedGivesTheHostItsData(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	create := func(name string, by security.User) module.Seeder {
		return func(ctx context.Context) error {
			_, err := a.books.Create(ctx, name, by.ID)
			return err
		}
	}

	a.Seed(t, create("Dune", alice), create("Emma", bob))
	want := []bookDto{{Name: "Dune", CreatedBy: alice.ID}, {Name: "Emma", CreatedBy: bob.ID}, firstBook}
	wantBooks(t, a, want...)

	failed := failure(t, func(tb testing.TB) {
		a.Seed(tb, create("Persuasion", alice), func(context.Context) error { return errors.New("no data") })
	})
	if !strings.Contains(failed, "no data") {
		t.Errorf("the failure is %q, want that of the seeder", failed)
	}
	wantBooks(t, a, want...)
}

func TestTheModulesOfAHostReceiveTheEvents(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.Seed(t, func(ctx context.Context) error {
		id, err := a.books.Create(ctx, "Dune", alice.ID)
		if err != nil {
			return err
		}
		return a.books.Rename(ctx, id, "Dune Messiah", alice.ID)
	})
	if want := []string{"Dune Messiah"}; !cmp.Equal(a.library.renamed, want) {
		t.Errorf("the library received %q, want %q", a.library.renamed, want)
	}
}

func TestAHostThatCannotStartFailsTheTest(t *testing.T) {
	t.Parallel()
	unnamed := func(testkit.Services) ([]module.Module, error) { return []module.Module{descriptor{}}, nil }
	tests := map[string]struct {
		modules func(testkit.Services) ([]module.Module, error)
		want    string
	}{
		"modules that cannot be built": {func(testkit.Services) ([]module.Module, error) { return nil, errors.New("no option") }, "no option"},
		"a module without a name":      {unnamed, "no name"},
		"a permission defined twice": {func(testkit.Services) ([]module.Module, error) {
			return []module.Module{&library{}, descriptor{Name: "copy", Permissions: permissions()}}, nil
		}, "Library"},
		"a failing seeder": {func(testkit.Services) ([]module.Module, error) {
			seeder := func(context.Context) error { return errors.New("no role") }
			return []module.Module{descriptor{Name: "roles", Seeders: []module.Seeder{seeder}}}, nil
		}, "no role"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			failed := failure(t, func(tb testing.TB) { testkit.NewHost(tb, &postgres, test.modules) })
			if !strings.Contains(failed, test.want) {
				t.Errorf("the failure is %q, want it to say %q", failed, test.want)
			}
		})
	}
}

func TestAnUnexpectedAnswerFailsTheTest(t *testing.T) {
	t.Parallel()
	refused := &testkit.Response{Status: http.StatusConflict, Body: []byte(`{"status":409,"code":"Books:NameTaken"}`)}
	var into bookDto
	tests := map[string]struct {
		check func(tb testing.TB)
		want  string
	}{
		"another status":           {func(tb testing.TB) { refused.Want(tb, http.StatusOK, nil) }, "Books:NameTaken"},
		"a body of another form":   {func(tb testing.TB) { (&testkit.Response{Status: 200, Body: []byte("[]")}).Want(tb, 200, &into) }, "[]"},
		"another status of error":  {func(tb testing.TB) { refused.WantProblem(tb, http.StatusNotFound, "Books:NameTaken") }, "409"},
		"another code":             {func(tb testing.TB) { refused.WantProblem(tb, http.StatusConflict, "Books:Other") }, "Books:NameTaken"},
		"an error that is no JSON": {func(tb testing.TB) { (&testkit.Response{Status: 404, Body: []byte("404")}).WantProblem(tb, 404, "") }, "404"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if failed := failure(t, test.check); !strings.Contains(failed, test.want) {
				t.Errorf("the failure is %q, want it to say %q", failed, test.want)
			}
		})
	}
}

func TestOfRequestsSentAtOnceOneSucceeds(t *testing.T) {
	t.Parallel()
	answers := func(statuses ...int) []*testkit.Response {
		return testkit.AtOnce(len(statuses), func(i int) *testkit.Response {
			return &testkit.Response{Status: statuses[i], Body: []byte(`{"code":"Books:NameTaken"}`)}
		})
	}
	check := func(tb testing.TB, responses []*testkit.Response) {
		testkit.WantOneSuccess(tb, responses, http.StatusCreated, http.StatusConflict, "Books:NameTaken")
	}
	check(t, answers(409, 201, 409))
	for want, responses := range map[string][]*testkit.Response{
		"0 requests": answers(409, 409), "2 requests": answers(201, 409, 201), "500": answers(201, 500),
	} {
		if failed := failure(t, func(tb testing.TB) { check(tb, responses) }); !strings.Contains(failed, want) {
			t.Errorf("the failure is %q, want it to say %q", failed, want)
		}
	}
}

func TestWaitForLocksSeesWhoWaitsForATable(t *testing.T) {
	t.Parallel()
	db := testkit.Open(t, postgres.NewDatabase(t))
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE books (id int)"); err != nil {
		t.Fatal(err)
	}
	holder, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holder.ExecContext(t.Context(), "LOCK TABLE books"); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() {
		_, err := db.ExecContext(t.Context(), "DELETE FROM books")
		ended <- err
	}()
	testkit.WaitForLocks(t, db, 1, "books")
	select {
	case err := <-ended:
		t.Errorf("nobody waited: %v", err)
	default:
	}
	if err := holder.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-ended; err != nil {
		t.Error(err)
	}
}

// What Do does not write, such as an upload, goes through Send.
func TestSendMakesAnyRequest(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/library/books", strings.NewReader("{"))
	request.Header.Set("Content-Type", "application/json")
	a.As(alice).Send(request).WantProblem(t, http.StatusUnprocessableEntity, "Web:InvalidInput")
}

// The modules of an application may be tested on its own host.
func TestAnyHostTakesTheFakeUserFromTheAuthenticator(t *testing.T) {
	t.Parallel()
	unprotected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _ := security.CurrentUser(r.Context())
		if _, err := fmt.Fprintf(w, "%q", user.Name); err != nil {
			t.Error(err)
		}
	})
	host := security.Middleware(testkit.Authenticator{}, web.WriteError)(unprotected)
	tests := map[string]struct {
		handler http.Handler
		user    security.User
		want    string
	}{
		"a user":                           {host, alice, alice.Name},
		"nobody":                           {host, security.User{}, ""},
		"a host that authenticates nobody": {unprotected, alice, ""},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var got string
			testkit.NewClient(test.handler).As(test.user).Do(t, http.MethodGet, "/", nil).Want(t, http.StatusOK, &got)
			if got != test.want {
				t.Errorf("the handler saw %q, want %q", got, test.want)
			}
		})
	}
}

func TestAResponseHasOnlyTheHeadersThatWereSent(t *testing.T) {
	t.Parallel()
	client := testkit.NewClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Early", "sent")
		w.WriteHeader(http.StatusNoContent)
		w.Header().Set("Late", "lost")
	}))
	header := client.Do(t, http.MethodGet, "/", nil).Header
	if header.Get("Early") != "sent" || header.Get("Late") != "" {
		t.Errorf("the headers are %v, want only Early", header)
	}
}

func TestAnAnswerReplacesWhatItsTargetHeld(t *testing.T) {
	t.Parallel()
	got := bookDto{Name: "Dune", CreatedBy: alice.ID}
	(&testkit.Response{Status: http.StatusOK, Body: []byte(`{"name":"Emma"}`)}).Want(t, http.StatusOK, &got)
	if want := (bookDto{Name: "Emma"}); got != want {
		t.Errorf("the answer is %v, want %v", got, want)
	}
}

func TestADatabaseIsEmptyAndLastsForItsTest(t *testing.T) {
	t.Parallel()
	const tables = "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'"
	var url string
	t.Run("the test", func(t *testing.T) {
		url = postgres.NewDatabase(t)
		if other := postgres.NewDatabase(t); other == url {
			t.Errorf("two databases have the URL %s", url)
		}
		var got int
		if err := testkit.Open(t, url).QueryRowContext(t.Context(), tables).Scan(&got); err != nil || got != 0 {
			t.Errorf("the database has %d tables, %v, want none", got, err)
		}
	})
	if err := testkit.Open(t, url).PingContext(t.Context()); err == nil {
		t.Error("the database outlived its test")
	}
}

func TestPostgresNeedsToBeRunByTestMain(t *testing.T) {
	t.Parallel()
	failed := failure(t, func(tb testing.TB) { new(testkit.Postgres).NewDatabase(tb) })
	if !strings.Contains(failed, "TestMain") {
		t.Errorf("the failure is %q, want it to name TestMain", failed)
	}
}

// failure returns what check fails with, nothing when it passes.
func failure(t *testing.T, check func(tb testing.TB)) string {
	t.Helper()
	tb := &failing{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		check(tb)
	}()
	<-done
	return tb.message
}

// failing keeps the failures of a test, which goes on.
type failing struct {
	testing.TB
	message string
}

func (f *failing) Errorf(format string, args ...any) { f.message += fmt.Sprintf(format, args...) }

func (f *failing) Fatalf(format string, args ...any) {
	f.Errorf(format, args...)
	runtime.Goexit()
}
