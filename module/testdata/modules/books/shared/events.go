// Package shared holds what other modules know of books.
package shared

// BookRemoved tells that a book left the catalogue.
type BookRemoved struct {
	Title string
}
