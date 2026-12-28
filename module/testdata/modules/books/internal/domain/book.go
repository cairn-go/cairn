// Package domain holds the book and its repository.
package domain

import (
	"context"
	"errors"
)

// Book is a title of the catalogue.
type Book struct {
	title string
}

// NewBook returns a book; it needs a title.
func NewBook(title string) (*Book, error) {
	if title == "" {
		return nil, errors.New("a book needs a title")
	}
	return &Book{title: title}, nil
}

// Title is the book's title.
func (b *Book) Title() string { return b.title }

// BookRepository stores books.
type BookRepository interface {
	Insert(ctx context.Context, book *Book) error
	List(ctx context.Context) ([]*Book, error)
}
