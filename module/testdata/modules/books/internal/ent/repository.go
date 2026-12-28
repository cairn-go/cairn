// Package ent stands where a module keeps its persistence. This fixture keeps
// its books in memory: persistence itself is entcore's to test.
package ent

import (
	"context"
	"embed"
	"io/fs"
	"slices"

	"github.com/cairn-go/cairn/module/testdata/modules/books/internal/domain"
)

//go:embed *.sql
var migrations embed.FS

// Migrations are the module's SQL migrations.
func Migrations() fs.FS { return migrations }

// BookRepository implements the domain's interface of the same name.
type BookRepository struct {
	books []*domain.Book
}

// NewBookRepository returns an empty repository.
func NewBookRepository() *BookRepository { return &BookRepository{} }

// Insert adds a book.
func (r *BookRepository) Insert(_ context.Context, book *domain.Book) error {
	r.books = append(r.books, book)
	return nil
}

// List returns every book.
func (r *BookRepository) List(context.Context) ([]*domain.Book, error) {
	return slices.Clone(r.books), nil
}
