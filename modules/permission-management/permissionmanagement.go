// Package permissionmanagement is the module of the permissions granted to roles
// and users. It answers the permission checks of every module of the host. It is
// the counterpart of ABP's PermissionManagement module.
package permissionmanagement

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	identity "github.com/cairn-go/cairn/modules/identity/contracts"
	"github.com/cairn-go/cairn/modules/permission-management/contracts"
	"github.com/cairn-go/cairn/modules/permission-management/internal/application"
	"github.com/cairn-go/cairn/modules/permission-management/internal/ent"
	"github.com/cairn-go/cairn/modules/permission-management/internal/httpapi"
	"github.com/cairn-go/cairn/uow"
)

// Config holds what the module needs. All of it is required.
type Config struct {
	DB         *sql.DB
	UnitOfWork *uow.Runner
	// Permissions has the definitions of every module of the host, this one
	// included. The host may give it empty, and fills it before it seeds and serves.
	Permissions *authorization.Registry
	// Users and Roles are those of identity, which the host lists before this module.
	Users identity.UserIntegrationService
	Roles identity.RoleIntegrationService
}

// Module is the module descriptor.
type Module struct {
	permissions *application.PermissionAppService
	integration *application.PermissionIntegrationService
	checker     *application.Checker
	seeder      *application.AdminSeeder
	roleDeleted *application.RoleDeletedHandler
	migrations  fs.FS
}

// New wires the module's layers.
func New(config Config) (*Module, error) {
	if config.DB == nil || config.UnitOfWork == nil || config.Permissions == nil || config.Users == nil || config.Roles == nil {
		return nil, errors.New("permission-management: DB, UnitOfWork, Permissions, Users and Roles are required")
	}
	migrations, err := ent.Migrations()
	if err != nil {
		return nil, fmt.Errorf("permission-management: %w", err)
	}
	grants := ent.NewGrantsRepository(ent.NewClient(config.DB))
	checker := application.NewChecker(grants, config.Users, config.Permissions)
	return &Module{
		permissions: application.NewPermissionAppService(grants, config.Users, config.Roles, config.Permissions, checker, config.UnitOfWork),
		integration: application.NewPermissionIntegrationService(grants, config.Users, config.Permissions),
		checker:     checker,
		seeder:      application.NewAdminSeeder(grants, config.Roles, config.Permissions),
		roleDeleted: application.NewRoleDeletedHandler(grants),
		migrations:  migrations,
	}, nil
}

// Checker answers for the permissions of the current user, in every module.
func (m *Module) Checker() authorization.Checker { return m.checker }

// Integration is the contract by which other modules ask what a user may do.
func (m *Module) Integration() contracts.PermissionIntegrationService { return m.integration }

// Descriptor declares the module to the host.
func (m *Module) Descriptor() module.Descriptor {
	return module.Descriptor{
		Name:          "permission-management",
		Permissions:   contracts.Permissions(),
		Migrations:    m.migrations,
		Routes:        httpapi.Routes(m.permissions),
		EventHandlers: func(bus *events.Bus) { events.Subscribe(bus, m.roleDeleted.Handle) },
		Seeders:       []module.Seeder{m.seeder.Seed},
	}
}
