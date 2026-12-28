// Package application holds the use cases of loans.
package application

import (
	"context"
	"time"
	"uuid"

	"github.com/cairn-go/cairn/entcore/testdata/modules/loans/internal/domain"
	"github.com/cairn-go/cairn/uow"
)

// LoanAppService implements the contract of the same name.
type LoanAppService struct {
	loans domain.LoanRepository
	uow   *uow.Runner
	now   func() time.Time
}

// NewLoanAppService returns the service.
func NewLoanAppService(loans domain.LoanRepository, runner *uow.Runner, now func() time.Time) *LoanAppService {
	return &LoanAppService{loans: loans, uow: runner, now: now}
}

// Lend lends a book, which nobody else may have.
func (s *LoanAppService) Lend(ctx context.Context, bookID uuid.UUID, borrower string) error {
	loan, err := domain.NewLoan(uuid.NewV7(), bookID, borrower)
	if err != nil {
		return err
	}
	loan.MarkCreated(s.now(), uuid.Nil())
	return s.uow.Do(ctx, func(ctx context.Context) error { return s.loans.Insert(ctx, loan) })
}

// Count returns how many books someone has.
func (s *LoanAppService) Count(ctx context.Context, borrower string) (int, error) {
	return s.loans.CountOfBorrower(ctx, borrower)
}

// RenameBorrower changes the name of a borrower.
func (s *LoanAppService) RenameBorrower(ctx context.Context, from, to string, by uuid.UUID) error {
	to, err := domain.ValidBorrower(to)
	if err != nil {
		return err
	}
	return s.uow.Do(ctx, func(ctx context.Context) error {
		return s.loans.RenameBorrower(ctx, from, to, s.now(), by)
	})
}
