// Package identity is the module of the users and their roles: a local copy of the
// identity provider's accounts, and the roles that administrators give them. It
// is the counterpart of ABP's Identity module.
package identity

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/modules/identity/contracts"
	"github.com/cairn-go/cairn/modules/identity/internal/application"
	"github.com/cairn-go/cairn/modules/identity/internal/ent"
	"github.com/cairn-go/cairn/modules/identity/internal/httpapi"
	"github.com/cairn-go/cairn/uow"
)

// Config holds what the module needs. All of it is required.
type Config struct {
	DB         *sql.DB
	UnitOfWork *uow.Runner
	// Checker answers for the permissions of the current user. The one of
	// permission-management needs this module's roles, so the host builds it later
	// and gives here a checker that passes the question on.
	Checker authorization.Checker
	Now     func() time.Time
}

// Module is the module descriptor.
type Module struct {
	users           *application.UserAppService
	roles           *application.RoleAppService
	userIntegration *application.UserIntegrationService
	roleIntegration *application.RoleIntegrationService
	seeder          *application.RoleSeeder
	migrations      fs.FS
}

// New wires the module's layers.
func New(config Config) (*Module, error) {
	if config.DB == nil || config.UnitOfWork == nil || config.Checker == nil || config.Now == nil {
		return nil, errors.New("identity: DB, UnitOfWork, Checker and Now are required")
	}
	migrations, err := ent.Migrations()
	if err != nil {
		return nil, fmt.Errorf("identity: %w", err)
	}
	client := ent.NewClient(config.DB)
	users, roles := ent.NewUserRepository(client), ent.NewRoleRepository(client)
	return &Module{
		users:           application.NewUserAppService(users, roles, config.Checker, config.UnitOfWork, config.Now),
		roles:           application.NewRoleAppService(roles, users, config.Checker, config.UnitOfWork, config.Now),
		userIntegration: application.NewUserIntegrationService(users, roles, config.UnitOfWork, config.Now),
		roleIntegration: application.NewRoleIntegrationService(roles),
		seeder:          application.NewRoleSeeder(roles, config.Now),
		migrations:      migrations,
	}, nil
}

// UserIntegration is the contract by which other modules create users and ask for
// their roles.
func (m *Module) UserIntegration() contracts.UserIntegrationService { return m.userIntegration }

// RoleIntegration is the contract by which other modules find the role admin.
func (m *Module) RoleIntegration() contracts.RoleIntegrationService { return m.roleIntegration }

// Descriptor declares the module to the host.
func (m *Module) Descriptor() module.Descriptor {
	return module.Descriptor{
		Name:        "identity",
		Permissions: contracts.Permissions(),
		Migrations:  m.migrations,
		Routes:      httpapi.Routes(m.users, m.roles),
		Seeders:     []module.Seeder{m.seeder.Seed},
	}
}
