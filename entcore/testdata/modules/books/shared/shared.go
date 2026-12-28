// Package shared holds what other modules may know of books.
package shared

// The most characters that a book's name and the text of a review may have.
const (
	MaxNameLength   = 64
	MaxReviewLength = 1000
)

// The codes of the module's errors.
const (
	CodeBookNotFound = "Books:NotFound"
	CodeNameTaken    = "Books:NameTaken"
)

// BookRenamed is raised when a book gets another name.
type BookRenamed struct {
	Name string
}
