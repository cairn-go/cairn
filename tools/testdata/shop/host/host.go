// Package host puts the modules of the shop together, with those of Cairn, and serves
// them with the pages of the app.
package host

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/modules/account"
	"github.com/cairn-go/cairn/modules/identity"
	permissionmanagement "github.com/cairn-go/cairn/modules/permission-management"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/session"
	"github.com/cairn-go/cairn/uow"
	"github.com/cairn-go/cairn/web"

	"example.test/shop/modules/drafts"
	"example.test/shop/modules/greetings"
	"example.test/shop/modules/orders"
)

// Services are what the host shares between its modules.
type Services struct {
	DB         *sql.DB
	UnitOfWork *uow.Runner
	Sessions   *session.Store
	// Permissions gets the definitions of the modules once they are all built.
	Permissions *authorization.Registry
	SignIn      account.SignInConfig
	Logger      *slog.Logger
}

// NewServices returns the services on db, which it does not use yet.
func NewServices(db *sql.DB, bus *events.Bus, signIn account.SignInConfig, logger *slog.Logger) (Services, error) {
	runner := uow.New(db, bus, logger)
	sessions, err := session.New(session.Config{DB: db, UnitOfWork: runner, Now: time.Now, Lifetime: 24 * time.Hour})
	return Services{
		DB: db, UnitOfWork: runner, Sessions: sessions, Permissions: authorization.NewRegistry(), SignIn: signIn, Logger: logger,
	}, err
}

// Modules builds the modules of the host, each one after those it uses.
func Modules(services Services) ([]module.Module, error) {
	checker := new(lateChecker)
	users, err := identity.New(identity.Config{
		DB: services.DB, UnitOfWork: services.UnitOfWork, Checker: checker, Now: time.Now,
	})
	if err != nil {
		return nil, err
	}
	permissions, err := permissionmanagement.New(permissionmanagement.Config{
		DB: services.DB, UnitOfWork: services.UnitOfWork, Permissions: services.Permissions,
		Users: users.UserIntegration(), Roles: users.RoleIntegration(),
	})
	if err != nil {
		return nil, err
	}
	checker.Checker = permissions.Checker()
	accounts, err := account.New(account.Config{
		UnitOfWork: services.UnitOfWork, Users: users.UserIntegration(), Permissions: permissions.Integration(),
		Sessions: services.Sessions, Logger: services.Logger, SignIn: services.SignIn,
	})
	if err != nil {
		return nil, err
	}
	ownOrders, err := orders.New(orders.Config{DB: services.DB, UnitOfWork: services.UnitOfWork, Checker: permissions.Checker()})
	if err != nil {
		return nil, err
	}
	return []module.Module{services.Sessions, users, permissions, accounts, ownOrders, greetings.Module{}, drafts.Module{}}, nil
}

// A lateChecker is given to identity, which is built before permission-management, whose
// checker needs it.
type lateChecker struct{ authorization.Checker }

// A Host is the application, wired.
type Host struct {
	db      *sql.DB
	uow     *uow.Runner
	app     *module.Application
	logger  *slog.Logger
	handler http.Handler
}

// New wires the application on db. pages are the files of the app, as Vite builds them.
func New(db *sql.DB, signIn account.SignInConfig, pages fs.FS, logger *slog.Logger) (*Host, error) {
	// The browser adds the cookie of the session to what other sites send.
	protection := http.NewCrossOriginProtection()
	if signIn.PublicURL != "" {
		if err := protection.AddTrustedOrigin(signIn.PublicURL); err != nil {
			return nil, err
		}
	}
	bus := events.NewBus()
	services, err := NewServices(db, bus, signIn, logger)
	if err != nil {
		return nil, err
	}
	built, err := Modules(services)
	if err != nil {
		return nil, err
	}
	app, err := module.Compose(built...)
	if err != nil {
		return nil, err
	}
	for _, m := range app.Modules() {
		if err := services.Permissions.Add(m.Permissions...); err != nil {
			return nil, err
		}
	}
	app.SubscribeHandlers(bus)

	api := http.NewServeMux()
	web.RegisterModules(api, web.Config{Title: "Shop", Version: "v1"}, app)
	mux := http.NewServeMux()
	app.RegisterHandlers(mux)
	mux.Handle(web.APIPrefix+"/", security.Middleware(services.Sessions, web.WriteError)(api))
	mux.Handle("/", servePages(pages))
	return &Host{db: db, uow: services.UnitOfWork, app: app, logger: logger, handler: protection.Handler(mux)}, nil
}

// Handler answers the requests.
func (h *Host) Handler() http.Handler { return h.handler }

// Migrate applies the migrations that the database does not have yet, then the seeders.
func (h *Host) Migrate(ctx context.Context) error {
	if err := entcore.Migrate(ctx, h.db, h.app, h.logger); err != nil {
		return err
	}
	return entcore.Seed(ctx, h.uow, h.app)
}

// servePages gives the files of the app and, at the address of a page, the document that
// starts it.
func servePages(pages fs.FS) http.Handler {
	files := http.FileServerFS(pages)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(pages, strings.TrimPrefix(r.URL.Path, "/")); errors.Is(err, fs.ErrNotExist) {
			http.ServeFileFS(w, r, pages, "index.html")
			return
		}
		files.ServeHTTP(w, r)
	})
}
