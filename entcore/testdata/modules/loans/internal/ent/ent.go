// Package ent keeps the loans in PostgreSQL.
package ent

import (
	"context"
	"database/sql"
	"embed"
	"io/fs"
	"time"
	"uuid"

	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/entcore/testdata/modules/loans/internal/domain"
	"github.com/cairn-go/cairn/entcore/testdata/modules/loans/internal/ent/gen"
	"github.com/cairn-go/cairn/entcore/testdata/modules/loans/internal/ent/gen/loan"
)

//go:embed migrations
var files embed.FS

// Migrations are the module's SQL migrations.
func Migrations() (fs.FS, error) { return fs.Sub(files, "migrations") }

// NewClient returns the module's ent client.
func NewClient(db *sql.DB) *gen.Client {
	return gen.NewClient(gen.Driver(entcore.NewDriver(db)))
}

// LoanRepository implements the domain's interface of the same name.
type LoanRepository struct {
	client *gen.Client
}

// NewLoanRepository returns the repository on the module's client.
func NewLoanRepository(client *gen.Client) *LoanRepository {
	return &LoanRepository{client: client}
}

// Insert adds a loan.
func (r *LoanRepository) Insert(ctx context.Context, l *domain.Loan) error {
	create := r.client.Loan.Create().
		SetID(entcore.ID(l.ID())).SetBookID(entcore.ID(l.BookID())).SetBorrower(l.Borrower())
	if err := entcore.SetAudit(create.Mutation(), &l.Audit); err != nil {
		return err
	}
	return create.Exec(ctx)
}

// CountOfBorrower returns how many books someone has.
func (r *LoanRepository) CountOfBorrower(ctx context.Context, borrower string) (int, error) {
	loans, err := r.client.Loan.Query().Where(loan.Borrower(borrower)).ForUpdate().All(ctx)
	return len(loans), err
}

// RenameBorrower is one statement, written by hand to show how. It also writes the
// audit, where nobody is NULL.
func (r *LoanRepository) RenameBorrower(ctx context.Context, from, to string, at time.Time, by uuid.UUID) error {
	_, err := r.client.ExecContext(ctx,
		"UPDATE loans_loans SET borrower = $2, updated_at = $3, updated_by = $4 WHERE borrower = $1",
		from, to, at, sql.Null[entcore.ID]{V: entcore.ID(by), Valid: by != uuid.Nil()})
	return err
}
