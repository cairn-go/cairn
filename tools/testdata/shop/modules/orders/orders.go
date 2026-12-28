// Package orders is a module with a table.
package orders

import (
	"database/sql"
	"io/fs"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/uow"

	"example.test/shop/modules/orders/contracts"
	"example.test/shop/modules/orders/internal/application"
	"example.test/shop/modules/orders/internal/ent"
	"example.test/shop/modules/orders/internal/httpapi"
)

// Config holds what the module needs. All of it is required.
type Config struct {
	DB         *sql.DB
	UnitOfWork *uow.Runner
	Checker    authorization.Checker
}

// Module is the module descriptor.
type Module struct {
	orders     contracts.OrderAppService
	migrations fs.FS
}

// New wires the module's layers.
func New(config Config) (*Module, error) {
	migrations, err := ent.Migrations()
	if err != nil {
		return nil, err
	}
	return &Module{
		orders:     application.NewOrderAppService(ent.NewOrderRepository(config.DB), config.Checker, config.UnitOfWork),
		migrations: migrations,
	}, nil
}

// Descriptor declares the module to the host.
func (m *Module) Descriptor() module.Descriptor {
	return module.Descriptor{
		Name: "orders", Permissions: contracts.Permissions(), Migrations: m.migrations, Routes: httpapi.Routes(m.orders),
	}
}
