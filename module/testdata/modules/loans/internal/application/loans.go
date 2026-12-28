// Package application holds the use cases of loans.
package application

import (
	"context"
	"slices"

	"github.com/cairn-go/cairn/module/testdata/modules/books/contracts"
	"github.com/cairn-go/cairn/module/testdata/modules/books/shared"
)

// LoanAppService implements the contract of the same name.
type LoanAppService struct {
	catalog   contracts.CatalogAppService
	available []string
}

// NewLoanAppService returns a service lending the books of the catalogue.
func NewLoanAppService(catalog contracts.CatalogAppService) *LoanAppService {
	return &LoanAppService{catalog: catalog, available: []string{}}
}

// Available lists the books that can be borrowed.
func (s *LoanAppService) Available(context.Context) ([]string, error) {
	return slices.Clone(s.available), nil
}

// Seed makes the whole catalogue available.
func (s *LoanAppService) Seed(ctx context.Context) error {
	titles, err := s.catalog.Titles(ctx)
	if err != nil {
		return err
	}
	s.available = titles
	return nil
}

// HandleBookRemoved stops lending a book that left the catalogue.
func (s *LoanAppService) HandleBookRemoved(_ context.Context, event shared.BookRemoved) error {
	s.available = slices.DeleteFunc(s.available, func(title string) bool { return title == event.Title })
	return nil
}
