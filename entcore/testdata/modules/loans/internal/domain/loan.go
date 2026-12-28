// Package domain holds the loan and its repository.
package domain

import (
	"context"
	"time"
	"uuid"

	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/entcore/testdata/modules/loans/shared"
	"github.com/cairn-go/cairn/validation"
)

// A Loan is an aggregate root.
type Loan struct {
	ddd.Audit

	id       uuid.UUID
	bookID   uuid.UUID
	borrower string
}

// NewLoan returns the loan of a book.
func NewLoan(id, bookID uuid.UUID, borrower string) (*Loan, error) {
	borrower, err := ValidBorrower(borrower)
	if err != nil {
		return nil, err
	}
	return &Loan{id: id, bookID: bookID, borrower: borrower}, nil
}

// ValidBorrower returns the name to keep for a borrower, or a validation error.
func ValidBorrower(name string) (string, error) {
	return validation.Required(name, "borrower", shared.MaxBorrowerLength)
}

// ID identifies the loan.
func (l *Loan) ID() uuid.UUID { return l.id }

// BookID is the book's id, in its own module.
func (l *Loan) BookID() uuid.UUID { return l.bookID }

// Borrower is who has the book.
func (l *Loan) Borrower() string { return l.borrower }

// LoanRepository stores loans.
type LoanRepository interface {
	Insert(ctx context.Context, loan *Loan) error
	// CountOfBorrower returns how many books someone has. In a unit of work, it
	// locks these loans until the end.
	CountOfBorrower(ctx context.Context, borrower string) (int, error)
	// RenameBorrower changes the borrower of all their loans at once, updated at
	// this time by this user.
	RenameBorrower(ctx context.Context, from, to string, at time.Time, by uuid.UUID) error
}
