// Package orders is a module with a table.
package orders

import (
	"io/fs"

	"github.com/cairn-go/cairn/module"

	"example.test/shop/modules/orders/internal/domain"
	"example.test/shop/modules/orders/internal/ent"
)

// Module is the module descriptor.
type Module struct {
	orders     domain.OrderRepository
	migrations fs.FS
}

// New wires the module's layers.
func New() (*Module, error) {
	migrations, err := ent.Migrations()
	if err != nil {
		return nil, err
	}
	return &Module{orders: ent.OrderRepository{}, migrations: migrations}, nil
}

// Descriptor declares the module to the host.
func (m *Module) Descriptor() module.Descriptor {
	return module.Descriptor{Name: "orders", Migrations: m.migrations}
}
