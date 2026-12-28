// Package application holds the use cases of books.
package application

import (
	"context"
	"slices"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/module/testdata/modules/books/contracts"
	"github.com/cairn-go/cairn/module/testdata/modules/books/internal/domain"
	"github.com/cairn-go/cairn/module/testdata/modules/books/shared"
)

// CatalogAppService implements the contract of the same name.
type CatalogAppService struct {
	books domain.BookRepository
}

// NewCatalogAppService returns the service over a repository.
func NewCatalogAppService(books domain.BookRepository) *CatalogAppService {
	return &CatalogAppService{books: books}
}

// Titles lists the titles of the catalogue.
func (s *CatalogAppService) Titles(ctx context.Context) ([]string, error) {
	books, err := s.books.List(ctx)
	if err != nil {
		return nil, err
	}
	titles := make([]string, 0, len(books))
	for _, book := range books {
		titles = append(titles, book.Title())
	}
	return titles, nil
}

// Create adds a book, unless the catalogue has its title already.
func (s *CatalogAppService) Create(ctx context.Context, input contracts.CreateBookDto) (contracts.BookDto, error) {
	present, err := s.Titles(ctx)
	if err != nil {
		return contracts.BookDto{}, err
	}
	if slices.Contains(present, input.Title) {
		return contracts.BookDto{}, apperror.New(apperror.Conflict, shared.CodeTitleTaken, "The catalogue has this title already.")
	}
	book, err := domain.NewBook(input.Title)
	if err != nil {
		return contracts.BookDto{}, err
	}
	if err := s.books.Insert(ctx, book); err != nil {
		return contracts.BookDto{}, err
	}
	return contracts.BookDto{Title: book.Title()}, nil
}

// CatalogSeeder fills an empty catalogue.
type CatalogSeeder struct {
	books  domain.BookRepository
	titles []string
}

// NewCatalogSeeder returns a seeder of these titles.
func NewCatalogSeeder(books domain.BookRepository, titles []string) *CatalogSeeder {
	return &CatalogSeeder{books: books, titles: titles}
}

// Seed adds the titles, unless the catalogue has books already.
func (s *CatalogSeeder) Seed(ctx context.Context) error {
	present, err := s.books.List(ctx)
	if err != nil || len(present) > 0 {
		return err
	}
	for _, title := range s.titles {
		book, err := domain.NewBook(title)
		if err != nil {
			return err
		}
		if err := s.books.Insert(ctx, book); err != nil {
			return err
		}
	}
	return nil
}
