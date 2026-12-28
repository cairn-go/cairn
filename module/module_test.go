package module_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/module/testdata/modules/books"
	"github.com/cairn-go/cairn/module/testdata/modules/books/shared"
	"github.com/cairn-go/cairn/module/testdata/modules/loans"
)

// declared is a module that declares what a test gives it.
type declared module.Descriptor

func (d declared) Descriptor() module.Descriptor { return module.Descriptor(d) }

func TestHostRunsModulesTogether(t *testing.T) {
	t.Parallel()
	booksModule, err := books.New(books.Config{FirstTitles: []string{"Emma", "Persuasion"}})
	if err != nil {
		t.Fatalf("books.New: %v", err)
	}
	loansModule, err := loans.New(loans.Config{Catalog: booksModule.Catalog()})
	if err != nil {
		t.Fatalf("loans.New: %v", err)
	}
	app := compose(t, booksModule, loansModule)

	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Test host", "1.0.0"))
	app.RegisterRoutes(func(name string) huma.API { return huma.NewGroup(api, "/"+name) })
	bus := events.NewBus()
	app.SubscribeHandlers(bus)
	if err := app.Seed(t.Context()); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	if got, want := get(t, mux, "/books/titles"), []string{"Emma", "Persuasion"}; !slices.Equal(got, want) {
		t.Errorf("the catalogue has %q, want %q", got, want)
	}
	// The seeder of loans reads the catalogue, so it ran after the one of books.
	if got, want := get(t, mux, "/loans/available"), []string{"Emma", "Persuasion"}; !slices.Equal(got, want) {
		t.Errorf("available books are %q, want %q", got, want)
	}

	if err := bus.Publish(t.Context(), shared.BookRemoved{Title: "Emma"}); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if got, want := get(t, mux, "/loans/available"), []string{"Persuasion"}; !slices.Equal(got, want) {
		t.Errorf("after the removal, available books are %q, want %q", got, want)
	}

	descriptors := app.Modules()
	migration, err := fs.ReadFile(descriptors[0].Migrations, "1_books.sql")
	if err != nil || !strings.HasPrefix(string(migration), "CREATE TABLE books_books") {
		t.Errorf("migration of books: %q, %v", migration, err)
	}
	permissions := descriptors[0].Permissions
	if len(permissions) != 1 || permissions[0].Name != "Books" || permissions[0].Permissions[0].Children[0].Name != "Books.Books.Create" {
		t.Errorf("permissions of books: %+v", permissions)
	}
}

func TestEachStepFollowsTheDeclaredOrder(t *testing.T) {
	t.Parallel()
	var steps []string
	note := func(name string) declared {
		return declared{
			Name:          name,
			Permissions:   []authorization.PermissionGroup{{Name: name}},
			Routes:        func(huma.API) { steps = append(steps, "routes of "+name) },
			Handlers:      func(*http.ServeMux) { steps = append(steps, "addresses of "+name) },
			EventHandlers: func(*events.Bus) { steps = append(steps, "handlers of "+name) },
			Seeders: []module.Seeder{
				func(context.Context) error { steps = append(steps, "first seeder of "+name); return nil },
				func(context.Context) error { steps = append(steps, "second seeder of "+name); return nil },
			},
		}
	}
	// Neither alphabetical nor reversed: only the declaration gives this order.
	app := compose(t, note("b"), note("c"), note("a"))

	app.RegisterRoutes(func(string) huma.API { return nil })
	app.RegisterHandlers(http.NewServeMux())
	app.SubscribeHandlers(events.NewBus())
	if err := app.Seed(t.Context()); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	want := []string{
		"routes of b", "routes of c", "routes of a",
		"addresses of b", "addresses of c", "addresses of a",
		"handlers of b", "handlers of c", "handlers of a",
		"first seeder of b", "second seeder of b",
		"first seeder of c", "second seeder of c",
		"first seeder of a", "second seeder of a",
	}
	if !slices.Equal(steps, want) {
		t.Errorf("steps ran as %q, want %q", steps, want)
	}
	var names, groups []string
	for _, descriptor := range app.Modules() {
		names = append(names, descriptor.Name)
		groups = append(groups, descriptor.Permissions[0].Name)
	}
	if want := []string{"b", "c", "a"}; !slices.Equal(names, want) || !slices.Equal(groups, want) {
		t.Errorf("modules are %q with permissions of %q, want %q", names, groups, want)
	}
}

func TestModuleMayDeclareOnlyItsName(t *testing.T) {
	t.Parallel()
	app := compose(t, declared{Name: "empty"})

	app.RegisterRoutes(func(name string) huma.API {
		t.Errorf("an API was asked for %s, which has no routes", name)
		return nil
	})
	app.RegisterHandlers(http.NewServeMux())
	app.SubscribeHandlers(events.NewBus())
	if err := app.Seed(t.Context()); err != nil {
		t.Errorf("Seed: %v", err)
	}
}

func TestSeedStopsAtTheFirstFailureAndNamesTheModule(t *testing.T) {
	t.Parallel()
	failure := errors.New("no space left")
	reached := false
	app := compose(t,
		declared{Name: "books", Seeders: []module.Seeder{func(context.Context) error { return failure }}},
		declared{Name: "loans", Seeders: []module.Seeder{func(context.Context) error { reached = true; return nil }}},
	)

	err := app.Seed(t.Context())

	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "books") {
		t.Errorf("got error %v, want one naming books and wrapping %v", err, failure)
	}
	if reached {
		t.Error("the seeder after the failure ran")
	}
}

func TestComposeRefusesModulesItCannotTellApart(t *testing.T) {
	t.Parallel()
	for name, modules := range map[string][]module.Module{
		"no name":   {declared{}},
		"same name": {declared{Name: "books"}, declared{Name: "loans"}, declared{Name: "books"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := module.Compose(modules...); err == nil {
				t.Error("the modules were accepted")
			}
		})
	}
}

func TestConstructorRefusesAMissingDependency(t *testing.T) {
	t.Parallel()
	if _, err := loans.New(loans.Config{}); err == nil {
		t.Error("loans was built without the catalogue it uses")
	}
}

func TestInternalLayersOfAnotherModuleDoNotCompile(t *testing.T) {
	t.Parallel()
	output, err := exec.CommandContext(t.Context(), "go", "build", "./testdata/modules/intruder").CombinedOutput()
	if err == nil {
		t.Fatal("a module importing an internal layer of another one compiled")
	}
	if want := "use of internal package"; !strings.Contains(string(output), want) {
		t.Errorf("the build failed with %q, want %q", output, want)
	}
}

func compose(t *testing.T, modules ...module.Module) *module.Application {
	t.Helper()
	app, err := module.Compose(modules...)
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	return app
}

func get(t *testing.T, handler http.Handler, path string) []string {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s answered %d: %s", path, recorder.Code, recorder.Body)
	}
	var titles []string
	if err := json.Unmarshal(recorder.Body.Bytes(), &titles); err != nil {
		t.Fatalf("read the answer of %s: %v", path, err)
	}
	return titles
}
