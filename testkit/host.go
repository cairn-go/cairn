// Package testkit runs tests against a real PostgreSQL and, through the HTTP API,
// against a host made of the modules under test. It is the counterpart of ABP's
// Volo.Abp.TestBase. A module's tests begin with:
//
//	var postgres testkit.Postgres
//
//	func TestMain(m *testing.M) { os.Exit(postgres.Run(m)) }
//
//	func newHost(t *testing.T) *testkit.Host {
//		return testkit.NewHost(t, &postgres, func(services testkit.Services) ([]module.Module, error) {
//			m, err := books.New(books.Config{
//				DB: services.DB, UnitOfWork: services.UnitOfWork, Checker: services.Checker, Now: time.Now,
//			})
//			return []module.Module{m}, err
//		})
//	}
//
// and a test calls the host as one of its users:
//
//	host := newHost(t)
//	host.As(alice).Do(t, http.MethodPost, "/api/books", input).Want(t, http.StatusCreated, &book)
//
// An application's own host is tested with hosting.NewForTest, [Postgres.NewDatabase],
// [NewClient] and [Authenticator].
package testkit

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"testing"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/uow"
	"github.com/cairn-go/cairn/web"
)

// Services are what a host shares between its modules.
type Services struct {
	DB         *sql.DB
	UnitOfWork *uow.Runner
	// Checker is the one of the [Host], which grants everything at first.
	Checker authorization.Checker
	// Permissions gets the definitions of the modules once all are built.
	Permissions *authorization.Registry
	// Logger writes to the output of the test.
	Logger *slog.Logger
}

// A Host is an application made of the modules under test. It is itself an
// anonymous client: [Client.As] gives one for a user.
type Host struct {
	*Client
	// Checker answers for the permissions, in the modules that got it.
	Checker *Checker

	uow *uow.Runner
}

// NewHost starts a host on an empty database of postgres, for the duration of
// the test: it applies the migrations of the modules, then runs their seeders.
// The function builds the modules, each one after those it uses. It gives them
// the options, the fakes and the contracts of other modules that the test wants.
func NewHost(tb testing.TB, postgres *Postgres, modules func(Services) ([]module.Module, error)) *Host {
	tb.Helper()
	db := Open(tb, postgres.NewDatabase(tb))
	bus, logger := events.NewBus(), slog.New(slog.NewTextHandler(tb.Output(), nil))
	h := &Host{Checker: &Checker{}, uow: uow.New(db, bus, logger)}
	registry := authorization.NewRegistry()

	built, err := modules(Services{DB: db, UnitOfWork: h.uow, Checker: h.Checker, Permissions: registry, Logger: logger})
	if err != nil {
		tb.Fatalf("testkit: build the modules: %v", err)
	}
	app, err := module.Compose(built...)
	if err != nil {
		tb.Fatalf("testkit: compose the modules: %v", err)
	}
	for _, m := range app.Modules() {
		if err := registry.Add(m.Permissions...); err != nil {
			tb.Fatalf("testkit: add the permissions of the module %s: %v", m.Name, err)
		}
	}
	app.SubscribeHandlers(bus)

	mux := http.NewServeMux()
	web.RegisterModules(mux, web.Config{Title: "Test", Version: "v1"}, app)
	outer := http.NewServeMux()
	app.RegisterHandlers(outer)
	outer.Handle("/", security.Middleware(Authenticator{}, web.WriteError)(mux))
	h.Client = NewClient(outer)

	if err := entcore.Migrate(tb.Context(), db, app, logger); err != nil {
		tb.Fatalf("testkit: migrate the database: %v", err)
	}
	if err := entcore.Seed(tb.Context(), h.uow, app); err != nil {
		tb.Fatalf("testkit: seed the database: %v", err)
	}
	return h
}

// Seed creates data for the test, with all the seeders in one unit of work: the
// contracts and the repositories of the modules work in it. They have no current
// user, unless they set one with [security.WithUser].
func (h *Host) Seed(tb testing.TB, seeders ...module.Seeder) {
	tb.Helper()
	err := h.uow.Do(tb.Context(), func(ctx context.Context) error {
		for _, seed := range seeders {
			if err := seed(ctx); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		tb.Fatalf("testkit: seed the test's data: %v", err)
	}
}
