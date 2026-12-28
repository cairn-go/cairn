// Package loans is a second module, to use two of them in one unit of work.
package loans

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/cairn-go/cairn/entcore/testdata/modules/loans/contracts"
	"github.com/cairn-go/cairn/entcore/testdata/modules/loans/internal/application"
	"github.com/cairn-go/cairn/entcore/testdata/modules/loans/internal/ent"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/uow"
)

// Config holds what the module needs.
type Config struct {
	DB         *sql.DB
	UnitOfWork *uow.Runner
	Now        func() time.Time
}

// Module is the module descriptor.
type Module struct {
	service    *application.LoanAppService
	migrations fs.FS
}

// New wires the module's layers.
func New(config Config) (*Module, error) {
	if config.DB == nil || config.UnitOfWork == nil || config.Now == nil {
		return nil, errors.New("loans: DB, UnitOfWork and Now are required")
	}
	migrations, err := ent.Migrations()
	if err != nil {
		return nil, fmt.Errorf("loans: %w", err)
	}
	repository := ent.NewLoanRepository(ent.NewClient(config.DB))
	return &Module{
		service:    application.NewLoanAppService(repository, config.UnitOfWork, config.Now),
		migrations: migrations,
	}, nil
}

// Loans is the contract that other modules use.
func (m *Module) Loans() contracts.LoanAppService { return m.service }

// Descriptor declares the module to the host.
func (m *Module) Descriptor() module.Descriptor {
	return module.Descriptor{Name: "loans", Migrations: m.migrations}
}
