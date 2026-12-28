// Package books is a module that keeps books in PostgreSQL: the example of the ent
// layer of every module.
package books

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/cairn-go/cairn/entcore/testdata/modules/books/contracts"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/internal/application"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/internal/ent"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/uow"
)

// Config holds what the module needs and its options.
type Config struct {
	DB         *sql.DB
	UnitOfWork *uow.Runner
	Now        func() time.Time
	// FirstBook is the book of a new catalogue.
	FirstBook string
}

// Module is the module descriptor.
type Module struct {
	service    *application.BookAppService
	seeder     *application.BookSeeder
	migrations fs.FS
}

// New wires the module's layers.
func New(config Config) (*Module, error) {
	if config.DB == nil || config.UnitOfWork == nil || config.Now == nil || config.FirstBook == "" {
		return nil, errors.New("books: DB, UnitOfWork, Now and FirstBook are required")
	}
	migrations, err := ent.Migrations()
	if err != nil {
		return nil, fmt.Errorf("books: %w", err)
	}
	repository := ent.NewBookRepository(ent.NewClient(config.DB))
	return &Module{
		service:    application.NewBookAppService(repository, config.UnitOfWork, config.Now),
		seeder:     application.NewBookSeeder(repository, config.Now, config.FirstBook),
		migrations: migrations,
	}, nil
}

// Books is the contract that other modules use.
func (m *Module) Books() contracts.BookAppService { return m.service }

// Descriptor declares the module to the host.
func (m *Module) Descriptor() module.Descriptor {
	return module.Descriptor{
		Name:       "books",
		Migrations: m.migrations,
		Seeders:    []module.Seeder{m.seeder.Seed},
	}
}
