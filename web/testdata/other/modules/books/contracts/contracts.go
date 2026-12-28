// Package contracts belongs to a second module whose folder is books.
package contracts

// ItemDto has the schema name of the other books' DTO.
type ItemDto struct {
	Pages int `json:"pages"`
}
