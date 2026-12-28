package hosting_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books"
	"github.com/cairn-go/cairn/entcore/testdata/modules/loans"
	"github.com/cairn-go/cairn/hosting"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/modules/account"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/testkit"
)

// Nothing listens there: what connects to the database fails at once.
const noDatabase = "postgres://nobody@127.0.0.1:1/none?connect_timeout=5"

var postgres testkit.Postgres

func TestMain(m *testing.M) { os.Exit(postgres.Run(m)) }

type descriptor module.Descriptor

func (d descriptor) Descriptor() module.Descriptor { return module.Descriptor(d) }

// visitor is a module that says who calls it.
var visitor = descriptor{Name: "visitor", Routes: func(api huma.API) {
	type output struct {
		Body string
	}
	answer := func(ctx context.Context, _ *struct{}) (*output, error) {
		user, err := security.RequireUser(ctx)
		return &output{Body: user.Name}, err
	}
	huma.Register(api, huma.Operation{OperationID: "get", Method: http.MethodGet, Path: ""}, answer)
	huma.Register(api, huma.Operation{OperationID: "greet", Method: http.MethodPost, Path: ""}, answer)
}}

// library is an application of two modules with tables, one with a seeder.
var library = hosting.Application{Title: "Library", Modules: func(services hosting.Services) ([]module.Module, error) {
	catalogue, err := books.New(books.Config{DB: services.DB, UnitOfWork: services.UnitOfWork, Now: time.Now, FirstBook: "Emma"})
	if err != nil {
		return nil, err
	}
	lending, err := loans.New(loans.Config{DB: services.DB, UnitOfWork: services.UnitOfWork, Now: time.Now})
	return []module.Module{catalogue, lending}, err
}}

// application has these modules, which need nothing.
func application(modules ...module.Module) hosting.Application {
	return hosting.Application{Title: "Test", Modules: func(hosting.Services) ([]module.Module, error) { return modules, nil }}
}

// capture is app, with its services written to services for the test.
func capture(app hosting.Application, services *hosting.Services) hosting.Application {
	modules := app.Modules
	app.Modules = func(given hosting.Services) ([]module.Module, error) {
		*services = given
		return modules(given)
	}
	return app
}

func newHost(t *testing.T, app hosting.Application, config hosting.Config) *hosting.Host {
	t.Helper()
	config.Logger = slog.New(slog.DiscardHandler)
	host, err := hosting.New(app, config)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	closeAfter(t, host)
	return host
}

func closeAfter(t *testing.T, host *hosting.Host) {
	t.Helper()
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
}

func migrate(t *testing.T, host *hosting.Host) {
	t.Helper()
	if err := host.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
}

func call(t *testing.T, host *hosting.Host, method, path string, cookie *http.Cookie, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody)
	maps.Copy(request.Header, header)
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	host.Handler().ServeHTTP(recorder, request)
	return recorder
}

// signIn returns the cookie of a new session.
func signIn(t *testing.T, services hosting.Services, user security.User) *http.Cookie {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/auth/callback", http.NoBody)
	cookie, err := services.Sessions.Create(request, user, "")
	if err != nil {
		t.Fatalf("create a session: %v", err)
	}
	return cookie
}

// addAdministrator writes the rows of a user who has the role admin, as the sign-in does.
func addAdministrator(t *testing.T, db *sql.DB, user security.User) {
	t.Helper()
	for _, statement := range []string{
		"INSERT INTO identity_users (id, created_at, subject, name, email) VALUES ($1, now(), 'ada', 'Ada', '')",
		"INSERT INTO identity_user_roles (id, user_id, role_id) SELECT gen_random_uuid(), $1, id FROM identity_roles WHERE name = 'admin'",
	} {
		if _, err := db.ExecContext(t.Context(), statement, user.ID.String()); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

// column returns the values of a query of one text column.
func column(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Error(err)
		}
	}()
	values := []string{}
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			t.Fatal(err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return values
}

func TestAHostDescribesItsAPIUnderTheTitleOfTheApplication(t *testing.T) {
	t.Parallel()
	// Wiring the host connects to nothing.
	host := newHost(t, hosting.Application{Title: "Library"}, hosting.Config{DatabaseURL: noDatabase})
	got := call(t, host, http.MethodGet, "/api/openapi.json", nil, nil)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"title":"Library"`) {
		t.Errorf("the OpenAPI document answered %d: %s", got.Code, got.Body)
	}
}

func TestAModuleKnowsTheUserOfTheSession(t *testing.T) {
	t.Parallel()
	var services hosting.Services
	host := newHost(t, capture(application(visitor), &services), hosting.Config{DatabaseURL: postgres.NewDatabase(t)})
	migrate(t, host)
	cookie := signIn(t, services, security.User{ID: uuid.NewV7(), Name: "Jane"})
	if got := call(t, host, http.MethodGet, "/api/visitor", cookie, nil); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "Jane") {
		t.Errorf("with a session, answered %d %s", got.Code, got.Body)
	}
	if got := call(t, host, http.MethodGet, "/api/visitor", nil, nil); got.Code != http.StatusUnauthorized {
		t.Errorf("without a session, answered %d %s", got.Code, got.Body)
	}
}

func TestMigrateAppliesTheMigrationsInModuleOrderThenSeeds(t *testing.T) {
	t.Parallel()
	url := postgres.NewDatabase(t)
	host := newHost(t, library, hosting.Config{DatabaseURL: url})
	for range 2 { // as each deployment does
		migrate(t, host)
	}
	db := testkit.Open(t, url)
	migrated := slices.Compact(column(t, db, "SELECT module FROM cairn_migrations ORDER BY ctid"))
	if want := []string{"session", "identity", "permission-management", "books", "loans"}; !cmp.Equal(migrated, want) {
		t.Errorf("the migrations applied are those of %q, want %q", migrated, want)
	}
	if got, want := column(t, db, "SELECT name FROM identity_roles"), []string{"admin"}; !cmp.Equal(got, want) {
		t.Errorf("the roles are %q, want %q", got, want)
	}
	if got, want := column(t, db, "SELECT name FROM books_books"), []string{"Emma"}; !cmp.Equal(got, want) {
		t.Errorf("the books are %q, want %q", got, want)
	}
}

func TestAFailedSeederLeavesNoData(t *testing.T) {
	t.Parallel()
	url := postgres.NewDatabase(t)
	errSeed := errors.New("no seed")
	failing := descriptor{Name: "failing", Seeders: []module.Seeder{func(context.Context) error { return errSeed }}}
	host := newHost(t, application(failing), hosting.Config{DatabaseURL: url})
	if err := host.Migrate(t.Context()); !errors.Is(err, errSeed) {
		t.Fatalf("Migrate returned %v, want %v", err, errSeed)
	}
	if got := column(t, testkit.Open(t, url), "SELECT name FROM identity_roles"); len(got) > 0 {
		t.Errorf("the roles %q were kept", got)
	}
}

// Every host looks for the role admin before it creates it.
func TestHostsThatStartTogetherSeedOnce(t *testing.T) {
	t.Parallel()
	url := postgres.NewDatabase(t)
	var hosts sync.WaitGroup
	for range 4 {
		host := newHost(t, library, hosting.Config{DatabaseURL: url})
		hosts.Go(func() {
			if err := host.Migrate(t.Context()); err != nil {
				t.Errorf("Migrate: %v", err)
			}
		})
	}
	hosts.Wait()
	if got := column(t, testkit.Open(t, url), "SELECT name FROM identity_roles"); len(got) != 1 {
		t.Errorf("the roles are %q, want one", got)
	}
}

// identity is built before permission-management, which answers its checks. The
// permissions of a module of the application, listed after both, are granted too.
func TestTheChecksOfEveryModuleReachPermissionManagement(t *testing.T) {
	t.Parallel()
	var services hosting.Services
	last := descriptor{
		Name: "last",
		Permissions: []authorization.PermissionGroup{{
			Name: "Last", Permissions: []authorization.Permission{{Name: "Last.Permission"}},
		}},
		Routes: func(api huma.API) {
			huma.Register(api, huma.Operation{OperationID: "get", Method: http.MethodGet, Path: ""},
				func(ctx context.Context, _ *struct{}) (*struct{}, error) {
					return nil, authorization.Require(ctx, services.Checker, "Last.Permission")
				})
		},
	}
	host := newHost(t, capture(application(last), &services), hosting.Config{DatabaseURL: postgres.NewDatabase(t)})
	migrate(t, host)
	administrator := security.User{ID: uuid.NewV7(), Name: "Ada"}
	addAdministrator(t, services.DB, administrator)
	ada, jane := signIn(t, services, administrator), signIn(t, services, security.User{ID: uuid.NewV7(), Name: "Jane"})

	grants := "/api/permission-management/permissions?providerName=U&providerKey=" + administrator.ID.String()
	for name, test := range map[string]struct {
		cookie  *http.Cookie
		want    string
		granted bool
		status  int
	}{
		"an administrator": {cookie: ada, granted: true},
		"another user":     {cookie: jane, status: http.StatusForbidden, want: "Authorization:PermissionNotGranted"},
		"anonymous":        {status: http.StatusUnauthorized, want: "Security:Unauthenticated"},
	} {
		for _, path := range []string{"/api/identity/users", grants, "/api/last"} {
			got := call(t, host, http.MethodGet, path, test.cookie, nil)
			if test.granted {
				if got.Code != http.StatusOK && got.Code != http.StatusNoContent {
					t.Errorf("%s, %s answered %d %s, want a success", name, path, got.Code, got.Body)
				}
				continue
			}
			if got.Code != test.status || !strings.Contains(got.Body.String(), test.want) {
				t.Errorf("%s, %s answered %d %s, want %d %s", name, path, got.Code, got.Body, test.status, test.want)
			}
		}
	}
}

func TestAHostRefusesTheSamePermissionTwice(t *testing.T) {
	t.Parallel()
	same := []authorization.PermissionGroup{{Name: "Same"}}
	_, err := hosting.New(application(descriptor{Name: "first", Permissions: same}, descriptor{Name: "second", Permissions: same}),
		hosting.Config{DatabaseURL: noDatabase, Logger: slog.New(slog.DiscardHandler)})
	if err == nil || !strings.Contains(err.Error(), "Same") {
		t.Errorf("New returned %v, want an error about the group Same", err)
	}
}

// permission-management only learns from an event of identity that a role is deleted.
func TestAHostGivesTheEventsToTheModules(t *testing.T) {
	t.Parallel()
	host, db := newTestHost(t, hosting.Application{Title: "Test"}, hosting.Config{})
	ada := security.User{ID: uuid.NewV7(), Name: "Ada"}
	addAdministrator(t, db, ada)
	client := testkit.NewClient(host.Handler()).As(ada)

	var role struct {
		ID string `json:"id"`
	}
	client.Do(t, http.MethodPost, "/api/identity/roles", map[string]string{"name": "Support"}).Want(t, http.StatusCreated, &role)
	client.Do(t, http.MethodPut, "/api/permission-management/permissions?providerName=R&providerKey="+role.ID,
		map[string][]string{"grantedNames": {"Identity.Users"}, "previousGrantedNames": {}}).Want(t, http.StatusNoContent, nil)
	granted := func() []string {
		return column(t, db, "SELECT name FROM permission_management_grants WHERE provider_key = '"+role.ID+"'")
	}
	if got, want := granted(), []string{"Identity.Users"}; !cmp.Equal(got, want) {
		t.Fatalf("the role is granted %q, want %q", got, want)
	}

	client.Do(t, http.MethodDelete, "/api/identity/roles/"+role.ID, nil).Want(t, http.StatusNoContent, nil)
	if got := granted(); len(got) > 0 {
		t.Errorf("the deleted role is still granted %q", got)
	}
}

// The tests of an application's modules begin like this one.
func TestAModuleIsTestedWithAFakeCurrentUser(t *testing.T) {
	t.Parallel()
	host, _ := newTestHost(t, application(visitor), hosting.Config{})
	client := testkit.NewClient(host.Handler())
	var name string
	client.As(security.User{ID: uuid.NewV7(), Name: "Bob"}).Do(t, http.MethodGet, "/api/visitor", nil).Want(t, http.StatusOK, &name)
	if name != "Bob" {
		t.Errorf("the module sees %q, want Bob", name)
	}
	client.Do(t, http.MethodGet, "/api/visitor", nil).WantProblem(t, http.StatusUnauthorized, security.CodeUnauthenticated)
}

// newTestHost returns a migrated host whose users are those of [testkit.Client], and its
// database.
func newTestHost(t *testing.T, app hosting.Application, config hosting.Config) (*hosting.Host, *sql.DB) {
	t.Helper()
	config.DatabaseURL, config.Logger = postgres.NewDatabase(t), slog.New(slog.DiscardHandler)
	host, err := hosting.NewForTest(app, config, testkit.Authenticator{})
	if err != nil {
		t.Fatalf("NewForTest: %v", err)
	}
	closeAfter(t, host)
	migrate(t, host)
	return host, testkit.Open(t, config.DatabaseURL)
}

func TestAnotherSiteCannotChangeAnything(t *testing.T) {
	t.Parallel()
	// Without a user, what reaches the module answers 401.
	host := newHost(t, application(visitor), hosting.Config{DatabaseURL: noDatabase})
	for name, test := range map[string]struct {
		method  string
		header  http.Header
		refused bool
	}{
		"same origin":                     {method: http.MethodPost, header: http.Header{"Sec-Fetch-Site": {"same-origin"}}},
		"not a browser":                   {method: http.MethodPost},
		"another site":                    {http.MethodPost, http.Header{"Sec-Fetch-Site": {"cross-site"}}, true},
		"another subdomain":               {http.MethodPost, http.Header{"Sec-Fetch-Site": {"same-site"}}, true},
		"another site, older browser":     {http.MethodPost, http.Header{"Origin": {"https://other.example"}}, true},
		"a link from another site, a GET": {method: http.MethodGet, header: http.Header{"Sec-Fetch-Site": {"cross-site"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := call(t, host, test.method, "/api/visitor", nil, test.header)
			if !test.refused {
				if got.Code != http.StatusUnauthorized {
					t.Errorf("answered %d %s, want the 401 of the module", got.Code, got.Body)
				}
				return
			}
			if got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), "Hosting:CrossSiteRequest") ||
				got.Header().Get("Content-Type") != "application/problem+json" {
				t.Errorf("answered %d %s, want a problem document that refuses", got.Code, got.Body)
			}
		})
	}
	// The sign-out is outside of the API.
	signOut := call(t, host, http.MethodPost, "/auth/logout", nil, http.Header{"Sec-Fetch-Site": {"same-site"}})
	if signOut.Code != http.StatusForbidden {
		t.Errorf("another site signs out: %d", signOut.Code)
	}
}

// A browser that sends no Sec-Fetch-Site is judged by Origin, which a proxy that
// changes Host would make look like another site.
func TestThePublicAddressIsTheSameSiteBehindAProxy(t *testing.T) {
	t.Parallel()
	host := newHost(t, application(visitor), hosting.Config{DatabaseURL: noDatabase, SignIn: signInAt("https://app.example.com")})
	for origin, want := range map[string]int{
		"https://app.example.com":   http.StatusUnauthorized, // it reached the module, without a session
		"https://other.example.com": http.StatusForbidden,
		"http://app.example.com":    http.StatusForbidden,
	} {
		if got := call(t, host, http.MethodPost, "/api/visitor", nil, http.Header{"Origin": {origin}}); got.Code != want {
			t.Errorf("from %s, answered %d %s, want %d", origin, got.Code, got.Body, want)
		}
	}
}

func signInAt(publicURL string) account.SignInConfig {
	return account.SignInConfig{PublicURL: publicURL, Issuer: "https://id.example.com", ClientID: "host", ClientSecret: "a secret"}
}

func TestThePublicURLIsAnOrigin(t *testing.T) {
	t.Parallel()
	for _, address := range []string{"app.example.com", "https://app.example.com/", "https://app.example.com/path"} {
		_, err := hosting.New(application(), hosting.Config{
			DatabaseURL: noDatabase, Logger: slog.New(slog.DiscardHandler), SignIn: signInAt(address),
		})
		if err == nil {
			t.Errorf("New accepts the public URL %q", address)
		}
	}
}

// What the module does there is tested with it.
func TestAHostServesTheSignIn(t *testing.T) {
	t.Parallel()
	host := newHost(t, application(), hosting.Config{DatabaseURL: noDatabase})
	got := call(t, host, http.MethodGet, "/auth/login", nil, nil)
	if got.Code != http.StatusSeeOther || !strings.HasPrefix(got.Header().Get("Location"), "/account/error?") {
		t.Errorf("without an identity provider, signing in answered %d %v", got.Code, got.Header())
	}
}

// The document of an error of the API would mean nothing to who clicks on "Sign out",
// nor to what asks for the health of the host.
func TestWithoutTheDatabaseOnlyTheAPIAnswersWithProblems(t *testing.T) {
	t.Parallel()
	host := newHost(t, application(visitor), hosting.Config{DatabaseURL: noDatabase})
	cookie := &http.Cookie{Name: "__Host-session", Value: rand.Text(), Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
	if got := call(t, host, http.MethodGet, "/api/visitor", cookie, nil); got.Code != http.StatusInternalServerError {
		t.Errorf("the API answered %d %s, want 500", got.Code, got.Body)
	}
	got := call(t, host, http.MethodPost, "/auth/logout", cookie, nil)
	if want := "/account/error?code=Account%3ASignOutFailed"; got.Code != http.StatusSeeOther || got.Header().Get("Location") != want {
		t.Errorf("signing out answered %d %v %s, want to go to %s", got.Code, got.Header(), got.Body, want)
	}
	if got := call(t, host, http.MethodGet, "/health", cookie, nil); got.Code != http.StatusOK {
		t.Errorf("the health check answered %d %s", got.Code, got.Body)
	}
}
