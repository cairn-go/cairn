// Package hosting is what the host of every application does: it opens the database and
// the shared services, puts the modules together, those of Cairn and those of the
// application, migrates and seeds, and serves. An application only says what is its own:
//
//	func Application() hosting.Application {
//		return hosting.Application{Title: "Shop", Modules: modules}
//	}
//
//	func modules(services hosting.Services) ([]module.Module, error) {
//		orders, err := orders.New(orders.Config{
//			DB: services.DB, UnitOfWork: services.UnitOfWork, Checker: services.Checker, Now: time.Now,
//		})
//		return []module.Module{orders}, err
//	}
//
// It is the counterpart of the host and of the DbMigrator project of ABP's templates.
package hosting

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/emailing"
	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/modules/account"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/uow"
	"github.com/cairn-go/cairn/web"
)

const codeCrossSiteRequest = "Hosting:CrossSiteRequest"

// An Application is what a host runs, besides what is common to all.
type Application struct {
	// Title names the application, in the document of its API and as the sender of its
	// emails.
	Title string
	// Modules builds the modules of the application, each one after those it uses. The
	// host lists them after those of Cairn: identity, permission-management and account.
	// It does no I/O: it also runs to migrate the database, and to write the OpenAPI
	// documents of the modules, with services that do not work.
	Modules func(services Services) ([]module.Module, error)
}

// Config holds the settings of a host.
type Config struct {
	// DatabaseURL is the PostgreSQL database, as a URL.
	DatabaseURL string
	// MigrateAtStartup makes [Host.Serve] call [Host.Migrate] first, for development.
	MigrateAtStartup bool
	// SignIn says how users sign in. Only a host that serves needs it.
	SignIn account.SignInConfig
	// Settings are where the application reads its own, with those of the files and of the
	// emails. Only a host that serves has some.
	Settings Settings
	// Blobs and Emails take the place of what these settings describe, as in a test. Nil,
	// [Services.Blobs] and [Services.Emails] use the settings.
	Blobs  BlobStore
	Emails emailing.Sender
	// Pages is the folder of the app, as Vite builds it, whose files [New] reads: the host
	// serves its pages. Empty, it serves none, as in development, where Vite does.
	Pages string
	// Commit is the hash of the commit that the host was built from, which its health
	// check tells. Empty when nobody knows it, as in development.
	Commit string
	Logger *slog.Logger
}

// A Host is an application, wired.
type Host struct {
	config  Config
	db      *sql.DB
	uow     *uow.Runner
	app     *module.Application
	handler http.Handler
}

// New wires app. It connects to nothing: [Host.Migrate], [Host.Serve] and the requests
// do. The caller closes the host.
func New(app Application, config Config) (*Host, error) { return newHost(app, config, nil) }

// NewForTest is New for the tests of an application's modules, with authenticator in place
// of the sessions: testkit.Authenticator gives each request the user that the test wants,
// when testkit.NewClient sends it. app is the real application, or one made for the test,
// with the module under test and the fakes that it gets.
//
// No setting leads here: the command of an application only calls [New], and the dependency
// check keeps testkit out of the product.
func NewForTest(app Application, config Config, authenticator security.Authenticator) (*Host, error) {
	if authenticator == nil {
		return nil, errors.New("hosting: a test gives the authenticator of its users")
	}
	return newHost(app, config, authenticator)
}

func newHost(app Application, config Config, authenticator security.Authenticator) (_ *Host, err error) {
	if app.Title == "" || config.Logger == nil {
		return nil, errors.New("hosting: the Title of the application and a Logger are required")
	}
	protection := http.NewCrossOriginProtection()
	if config.SignIn.PublicURL != "" {
		if err := protection.AddTrustedOrigin(config.SignIn.PublicURL); err != nil {
			return nil, fmt.Errorf("hosting: the public URL: %w", err)
		}
	}
	db, err := entcore.Open(config.DatabaseURL)
	if err != nil {
		// The error of a parser may quote the password.
		return nil, errors.New("DATABASE_URL cannot be read as the address of a PostgreSQL database")
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, db.Close())
		}
	}()
	bus := events.NewBus()
	services, modules, err := build(app, config, db, bus)
	if err != nil {
		return nil, err
	}
	h := &Host{config: config, db: db, uow: services.UnitOfWork}
	h.app, err = module.Compose(slices.Insert(modules, 0, module.Module(services.Sessions))...)
	if err != nil {
		return nil, fmt.Errorf("compose the modules: %w", err)
	}
	for _, m := range h.app.Modules() {
		if err := services.permissions.Add(m.Permissions...); err != nil {
			return nil, fmt.Errorf("define the permissions of %s: %w", m.Name, err)
		}
	}
	h.app.SubscribeHandlers(bus)

	if authenticator == nil {
		authenticator = services.Sessions
	}
	api := http.NewServeMux()
	web.RegisterModules(api, web.Config{Title: app.Title, Version: "v1"}, h.app)
	mux := http.NewServeMux()
	// Only the API has a current user. A failure to find one would answer a problem
	// document to somebody who is signing in or out.
	mux.Handle(web.APIPrefix+"/", security.Middleware(authenticator, web.WriteError)(api))
	mux.HandleFunc("GET /health", health(config.Commit))
	h.app.RegisterHandlers(mux)
	if config.Pages != "" {
		files, err := readPages(config.Pages)
		if err != nil {
			return nil, err
		}
		mux.Handle("/", files)
	}
	h.handler = refuseCrossSite(protection, mux)
	return h, nil
}

// refuseCrossSite refuses what a page of another origin sends with a method that may
// change something: the browser may add the cookie of the session to it. The pages at the
// public URL are not another origin, even when a proxy changes the header Host, with
// which protection compares the origin of a request.
func refuseCrossSite(protection *http.CrossOriginProtection, next http.Handler) http.Handler {
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.WriteError(w, r, apperror.New(apperror.Forbidden, codeCrossSiteRequest, "the request comes from a page of another site"))
	}))
	return protection.Handler(next)
}

// Close closes the database.
func (h *Host) Close() error { return h.db.Close() }

// Handler answers the requests, for a server or for a test in process.
func (h *Host) Handler() http.Handler { return h.handler }

// Migrate applies the migrations of the modules that the database does not have yet, then
// runs their seeders in one unit of work. Doing it again changes nothing.
func (h *Host) Migrate(ctx context.Context) error {
	if err := entcore.Migrate(ctx, h.db, h.app, h.config.Logger); err != nil {
		return err
	}
	return entcore.Seed(ctx, h.uow, h.app)
}
