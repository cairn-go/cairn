// Command openapi writes the OpenAPI document of each module of Cairn next to its
// React package, for "make generate". Its arguments are the folders of these
// packages, such as cairn/modules/identity/ui. An application has a command like
// this one for its own modules.
package main

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"time"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/modules/account"
	"github.com/cairn-go/cairn/modules/identity"
	permissionmanagement "github.com/cairn-go/cairn/modules/permission-management"
	"github.com/cairn-go/cairn/session"
	"github.com/cairn-go/cairn/uow"
	"github.com/cairn-go/cairn/web/openapi"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("the documents were not written", "error", err)
		os.Exit(1)
	}
}

func run(folders []string) error {
	modules, err := cairnModules()
	if err != nil {
		return err
	}
	return openapi.WriteDocuments(folders, modules...)
}

// cairnModules builds the modules of Cairn to read their routes. No service runs
// here. The modules only keep these: using them would panic.
func cairnModules() ([]module.Module, error) {
	db, logger := new(sql.DB), slog.Default()
	runner := uow.New(db, events.NewBus(), logger)
	sessions, err := session.New(session.Config{DB: db, UnitOfWork: runner, Now: time.Now, Lifetime: time.Hour})
	if err != nil {
		return nil, err
	}
	users, err := identity.New(identity.Config{DB: db, UnitOfWork: runner, Checker: nothingGranted{}, Now: time.Now})
	if err != nil {
		return nil, err
	}
	permissions, err := permissionmanagement.New(permissionmanagement.Config{
		DB: db, UnitOfWork: runner, Permissions: authorization.NewRegistry(),
		Users: users.UserIntegration(), Roles: users.RoleIntegration(),
	})
	if err != nil {
		return nil, err
	}
	accounts, err := account.New(account.Config{
		UnitOfWork: runner, Users: users.UserIntegration(), Permissions: permissions.Integration(),
		Sessions: sessions, Logger: logger,
	})
	if err != nil {
		return nil, err
	}
	return []module.Module{users, permissions, accounts}, nil
}

// nothingGranted stands in for the checker of permission-management, which needs
// identity, built before it. It is never asked.
type nothingGranted struct{}

// IsGranted implements [authorization.Checker].
func (nothingGranted) IsGranted(context.Context, string) (bool, error) { return false, nil }
