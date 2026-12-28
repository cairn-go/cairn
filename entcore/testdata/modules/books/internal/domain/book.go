// Package domain holds the book, with its reviews, and its repository.
package domain

import (
	"context"
	"slices"
	"uuid"

	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/shared"
	"github.com/cairn-go/cairn/validation"
)

// A Book is an aggregate root.
type Book struct {
	ddd.Audit
	ddd.Events

	id      uuid.UUID
	name    string
	reviews []Review
}

// A Review is a child of a book. It never changes.
type Review struct {
	ID   uuid.UUID
	Text string
}

// NewBook returns a book without reviews.
func NewBook(id uuid.UUID, name string) (*Book, error) {
	name, err := validation.Required(name, "name", shared.MaxNameLength)
	if err != nil {
		return nil, err
	}
	return &Book{id: id, name: name}, nil
}

// RestoreBook rebuilds a stored book.
func RestoreBook(id uuid.UUID, name string, reviews []Review, audit ddd.Audit) *Book {
	return &Book{Audit: audit, id: id, name: name, reviews: reviews}
}

// ID identifies the book.
func (b *Book) ID() uuid.UUID { return b.id }

// Name is unique among the books that are not deleted.
func (b *Book) Name() string { return b.name }

// Reviews are in the order they were added.
func (b *Book) Reviews() []Review { return slices.Clone(b.reviews) }

// Rename gives the book another name.
func (b *Book) Rename(name string) error {
	name, err := validation.Required(name, "name", shared.MaxNameLength)
	if err != nil || name == b.name {
		return err
	}
	b.name = name
	b.Raise(shared.BookRenamed{Name: name})
	return nil
}

// AddReview adds a review.
func (b *Book) AddReview(id uuid.UUID, text string) error {
	text, err := validation.Required(text, "text", shared.MaxReviewLength)
	if err != nil {
		return err
	}
	b.reviews = append(b.reviews, Review{ID: id, Text: text})
	return nil
}

// BookRepository stores books.
type BookRepository interface {
	// Get fails with a not found application error.
	Get(ctx context.Context, id uuid.UUID) (*Book, error)
	// GetList returns one page of the books, without their reviews, and how many
	// there are in all. By default they are sorted by name.
	GetList(ctx context.Context, sorting string, skipCount, maxResultCount int) ([]*Book, int64, error)
	Insert(ctx context.Context, book *Book) error
	Update(ctx context.Context, book *Book) error
	// Delete keeps the row, marked with the book's deletion.
	Delete(ctx context.Context, book *Book) error
}
