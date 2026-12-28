// Package contracts holds the application contracts of books.
package contracts

import (
	"context"

	"github.com/cairn-go/cairn/authorization"
)

// The module's permissions.
const (
	PermissionBooks       = "Books.Books"
	PermissionBooksCreate = "Books.Books.Create"
)

// Permissions are the permission definitions of the module.
func Permissions() []authorization.PermissionGroup {
	return []authorization.PermissionGroup{{
		Name: "Books",
		Permissions: []authorization.Permission{{
			Name:     PermissionBooks,
			Children: []authorization.Permission{{Name: PermissionBooksCreate}},
		}},
	}}
}

// CatalogAppService answers questions about the catalogue. It is open to everyone.
type CatalogAppService interface {
	Titles(ctx context.Context) ([]string, error)
	Create(ctx context.Context, input CreateBookDto) (BookDto, error)
}

// BookDto is a book of the catalogue.
type BookDto struct {
	Title string `json:"title"`
}

// CreateBookDto adds a book to the catalogue.
type CreateBookDto struct {
	Title string `json:"title" minLength:"1" maxLength:"256" doc:"Unique title of the book"`
}
