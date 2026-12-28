// Package books is a complete module, with every layer: a catalogue of titles.
package books

import (
	"errors"

	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/module/testdata/modules/books/contracts"
	"github.com/cairn-go/cairn/module/testdata/modules/books/internal/application"
	"github.com/cairn-go/cairn/module/testdata/modules/books/internal/ent"
	"github.com/cairn-go/cairn/module/testdata/modules/books/internal/httpapi"
)

// Config holds the module's options.
type Config struct {
	// FirstTitles are the books of a new catalogue.
	FirstTitles []string
}

// Module is the module descriptor.
type Module struct {
	catalog *application.CatalogAppService
	seeder  *application.CatalogSeeder
}

// New wires the module's layers.
func New(config Config) (*Module, error) {
	if len(config.FirstTitles) == 0 {
		return nil, errors.New("books: FirstTitles is empty")
	}
	repository := ent.NewBookRepository()
	return &Module{
		catalog: application.NewCatalogAppService(repository),
		seeder:  application.NewCatalogSeeder(repository, config.FirstTitles),
	}, nil
}

// Catalog is the contract that other modules use.
func (m *Module) Catalog() contracts.CatalogAppService { return m.catalog }

// Descriptor declares the module to the host.
func (m *Module) Descriptor() module.Descriptor {
	return module.Descriptor{
		Name:        "books",
		Permissions: contracts.Permissions(),
		Migrations:  ent.Migrations(),
		Routes:      httpapi.Routes(m.catalog),
		Seeders:     []module.Seeder{m.seeder.Seed},
	}
}
