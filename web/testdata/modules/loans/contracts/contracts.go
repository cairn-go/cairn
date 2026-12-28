// Package contracts holds the DTOs of lent books.
package contracts

// ItemDto has the name of a DTO of books.
type ItemDto struct {
	Borrower string `json:"borrower"`
}
