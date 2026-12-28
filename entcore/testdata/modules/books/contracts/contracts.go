// Package contracts holds what books offers to its callers.
package contracts

import (
	"context"
	"time"
	"uuid"

	"github.com/cairn-go/cairn/ddd"
)

// BookDto is a book as its callers see it.
type BookDto struct {
	ID        uuid.UUID
	Name      string
	Reviews   []string
	CreatedAt time.Time
	CreatedBy uuid.UUID
	UpdatedAt time.Time
	UpdatedBy uuid.UUID
}

// BookAppService manages the books. In this example it is open to everyone, and
// the caller says who they are.
type BookAppService interface {
	Create(ctx context.Context, name string, by uuid.UUID) (uuid.UUID, error)
	Get(ctx context.Context, id uuid.UUID) (BookDto, error)
	GetList(ctx context.Context, input ddd.PagedAndSortedResultRequestDto) (ddd.PagedResultDto[BookDto], error)
	Rename(ctx context.Context, id uuid.UUID, name string, by uuid.UUID) error
	Review(ctx context.Context, id uuid.UUID, text string, by uuid.UUID) error
	Delete(ctx context.Context, id, by uuid.UUID) error
}
