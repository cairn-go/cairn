// Package contracts holds the DTOs of a catalogue.
package contracts

// ItemDto has the name of a DTO of loans.
type ItemDto struct {
	Title string `json:"title"`
}

// CreateItemDto is a new book.
type CreateItemDto struct {
	Title   string `json:"title" minLength:"1" maxLength:"10"`
	Website string `json:"website,omitempty" format:"uri"`
}
