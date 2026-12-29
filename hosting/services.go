package hosting

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/emailing"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/modules/account"
	"github.com/cairn-go/cairn/modules/identity"
	permissionmanagement "github.com/cairn-go/cairn/modules/permission-management"
	"github.com/cairn-go/cairn/session"
	"github.com/cairn-go/cairn/uow"
)

// sessionLifetime is how often users sign in again, as in ASP.NET Core's cookie.
const sessionLifetime = 14 * 24 * time.Hour

// Services are what a host gives to the modules of its application.
type Services struct {
	DB         *sql.DB
	UnitOfWork *uow.Runner
	Sessions   *session.Store
	// Checker answers for the permissions of the current user, as permission-management
	// grants them.
	Checker authorization.Checker
	// Identity and PermissionManagement are the modules of Cairn that offer contracts to
	// others, such as identity's UserIntegration.
	Identity             *identity.Module
	PermissionManagement *permissionmanagement.Module
	// PublicURL is the address of the application for browsers, without a slash at its
	// end, for the links of an email. It is empty when the host does not serve.
	PublicURL string
	// Settings are where the application reads its own. See also [Services.Blobs] and
	// [Services.Emails].
	Settings Settings
	Logger   *slog.Logger

	// permissions gets the definitions of the modules once they are all built.
	permissions *authorization.Registry
	title       string
	blobs       BlobStore
	emails      emailing.Sender
}

// build returns the services on db, and the modules, those of Cairn first. It does not
// use db.
func build(app Application, config Config, db *sql.DB, bus *events.Bus) (Services, []module.Module, error) {
	services := Services{
		DB: db, UnitOfWork: uow.New(db, bus, config.Logger), PublicURL: config.SignIn.PublicURL,
		Settings: config.Settings, Logger: config.Logger,
		permissions: authorization.NewRegistry(), title: app.Title, blobs: config.Blobs, emails: config.Emails,
	}
	var err error
	services.Sessions, err = session.New(session.Config{DB: db, UnitOfWork: services.UnitOfWork, Now: time.Now, Lifetime: sessionLifetime})
	if err != nil {
		return Services{}, nil, err
	}
	checker := new(lateChecker)
	services.Identity, err = identity.New(identity.Config{DB: db, UnitOfWork: services.UnitOfWork, Checker: checker, Now: time.Now})
	if err != nil {
		return Services{}, nil, err
	}
	services.PermissionManagement, err = permissionmanagement.New(permissionmanagement.Config{
		DB: db, UnitOfWork: services.UnitOfWork, Permissions: services.permissions,
		Users: services.Identity.UserIntegration(), Roles: services.Identity.RoleIntegration(),
	})
	if err != nil {
		return Services{}, nil, err
	}
	services.Checker = services.PermissionManagement.Checker()
	checker.checker = services.Checker
	accounts, err := account.New(account.Config{
		UnitOfWork: services.UnitOfWork, Users: services.Identity.UserIntegration(), Permissions: services.PermissionManagement.Integration(),
		Sessions: services.Sessions, Logger: services.Logger, SignIn: config.SignIn,
	})
	if refused, ok := errors.AsType[*apperror.Error](err); ok && refused.Details()["field"] == "firstAdminEmail" {
		return Services{}, nil, fmt.Errorf("FIRST_ADMIN_EMAIL: %w", err)
	}
	if err != nil {
		return Services{}, nil, err
	}
	modules := []module.Module{services.Identity, services.PermissionManagement, accounts}
	if app.Modules == nil {
		return services, modules, nil
	}
	own, err := app.Modules(services)
	if err != nil {
		return Services{}, nil, fmt.Errorf("build the modules of the application: %w", err)
	}
	return services, append(modules, own...), nil
}

// A lateChecker breaks the one cycle between the modules of Cairn: identity checks
// permissions, and permission-management, which grants them, asks identity for the roles
// of the user. identity is built first, with an empty lateChecker, which grants nothing;
// [build] gives it the real checker before any request.
type lateChecker struct {
	checker authorization.Checker
}

// IsGranted implements [authorization.Checker].
func (l *lateChecker) IsGranted(ctx context.Context, name string) (bool, error) {
	if l.checker == nil {
		return false, nil
	}
	return l.checker.IsGranted(ctx, name)
}
