// Package contracts holds what loans offers to its callers.
package contracts

import (
	"context"
	"uuid"
)

// LoanAppService lends books.
type LoanAppService interface {
	Lend(ctx context.Context, bookID uuid.UUID, borrower string) error
	Count(ctx context.Context, borrower string) (int, error)
	RenameBorrower(ctx context.Context, from, to string, by uuid.UUID) error
}
