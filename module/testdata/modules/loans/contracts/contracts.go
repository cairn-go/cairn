// Package contracts holds the application contracts of loans.
package contracts

import "context"

// LoanAppService tells which books can be borrowed. It is open to everyone.
type LoanAppService interface {
	Available(ctx context.Context) ([]string, error)
}
