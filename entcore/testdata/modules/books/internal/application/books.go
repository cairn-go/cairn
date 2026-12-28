// Package application holds the use cases of books.
package application

import (
	"context"
	"time"
	"uuid"

	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/contracts"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/internal/domain"
	"github.com/cairn-go/cairn/uow"
)

// BookAppService implements the contract of the same name.
type BookAppService struct {
	books domain.BookRepository
	uow   *uow.Runner
	now   func() time.Time
}

// NewBookAppService returns the service.
func NewBookAppService(books domain.BookRepository, runner *uow.Runner, now func() time.Time) *BookAppService {
	return &BookAppService{books: books, uow: runner, now: now}
}

// Create adds a book.
func (s *BookAppService) Create(ctx context.Context, name string, by uuid.UUID) (uuid.UUID, error) {
	book, err := domain.NewBook(uuid.NewV7(), name)
	if err != nil {
		return uuid.Nil(), err
	}
	book.MarkCreated(s.now(), by)
	return book.ID(), s.uow.Do(ctx, func(ctx context.Context) error { return s.books.Insert(ctx, book) })
}

// Get returns a book.
func (s *BookAppService) Get(ctx context.Context, id uuid.UUID) (contracts.BookDto, error) {
	book, err := s.books.Get(ctx, id)
	if err != nil {
		return contracts.BookDto{}, err
	}
	return toDto(book), nil
}

// GetList returns one page of the books.
func (s *BookAppService) GetList(ctx context.Context, input ddd.PagedAndSortedResultRequestDto) (ddd.PagedResultDto[contracts.BookDto], error) {
	books, total, err := s.books.GetList(ctx, input.Sorting, input.SkipCount, input.MaxResultCount)
	if err != nil {
		return ddd.PagedResultDto[contracts.BookDto]{}, err
	}
	items := make([]contracts.BookDto, 0, len(books))
	for _, book := range books {
		items = append(items, toDto(book))
	}
	return ddd.NewPagedResultDto(total, items), nil
}

// Rename gives a book another name.
func (s *BookAppService) Rename(ctx context.Context, id uuid.UUID, name string, by uuid.UUID) error {
	return s.update(ctx, id, by, func(book *domain.Book) error { return book.Rename(name) })
}

// Review adds a review to a book.
func (s *BookAppService) Review(ctx context.Context, id uuid.UUID, text string, by uuid.UUID) error {
	return s.update(ctx, id, by, func(book *domain.Book) error {
		return book.AddReview(uuid.NewV7(), text)
	})
}

// Delete deletes a book.
func (s *BookAppService) Delete(ctx context.Context, id, by uuid.UUID) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		book, err := s.books.Get(ctx, id)
		if err != nil {
			return err
		}
		book.MarkDeleted(s.now(), by)
		return s.books.Delete(ctx, book)
	})
}

func (s *BookAppService) update(ctx context.Context, id, by uuid.UUID, change func(book *domain.Book) error) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		book, err := s.books.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := change(book); err != nil {
			return err
		}
		book.MarkUpdated(s.now(), by)
		return s.books.Update(ctx, book)
	})
}

func toDto(book *domain.Book) contracts.BookDto {
	reviews := make([]string, 0, len(book.Reviews()))
	for _, review := range book.Reviews() {
		reviews = append(reviews, review.Text)
	}
	return contracts.BookDto{
		ID: book.ID(), Name: book.Name(), Reviews: reviews,
		CreatedAt: book.CreatedAt(), CreatedBy: book.CreatedBy(),
		UpdatedAt: book.UpdatedAt(), UpdatedBy: book.UpdatedBy(),
	}
}

// BookSeeder makes sure that a book exists. It works for the application itself, on
// the domain: the access checks of a service are for users.
type BookSeeder struct {
	books domain.BookRepository
	now   func() time.Time
	name  string
}

// NewBookSeeder returns a seeder of the book of this name.
func NewBookSeeder(books domain.BookRepository, now func() time.Time, name string) *BookSeeder {
	return &BookSeeder{books: books, now: now, name: name}
}

// Seed adds the book to an empty catalogue, in the unit of work of the host.
func (s *BookSeeder) Seed(ctx context.Context) error {
	_, total, err := s.books.GetList(ctx, "", 0, 0)
	if err != nil || total > 0 {
		return err
	}
	book, err := domain.NewBook(uuid.NewV7(), s.name)
	if err != nil {
		return err
	}
	book.MarkCreated(s.now(), uuid.Nil())
	return s.books.Insert(ctx, book)
}
