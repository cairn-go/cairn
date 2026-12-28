// Package loans is a module that uses another one: it lends the books of the
// catalogue, and follows its events.
package loans

import (
	"errors"

	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/module/testdata/modules/books/contracts"
	"github.com/cairn-go/cairn/module/testdata/modules/loans/internal/application"
	"github.com/cairn-go/cairn/module/testdata/modules/loans/internal/httpapi"
)

// Config holds what the module needs from the host.
type Config struct {
	// Catalog is the contract of the books module.
	Catalog contracts.CatalogAppService
}

// Module is the module descriptor.
type Module struct {
	loans *application.LoanAppService
}

// New wires the module's layers.
func New(config Config) (*Module, error) {
	if config.Catalog == nil {
		return nil, errors.New("loans: Catalog is missing")
	}
	return &Module{loans: application.NewLoanAppService(config.Catalog)}, nil
}

// Descriptor declares the module to the host. It has neither permissions nor migrations.
func (m *Module) Descriptor() module.Descriptor {
	return module.Descriptor{
		Name:   "loans",
		Routes: httpapi.Routes(m.loans),
		EventHandlers: func(bus *events.Bus) {
			events.Subscribe(bus, m.loans.HandleBookRemoved)
		},
		Seeders: []module.Seeder{m.loans.Seed},
	}
}
