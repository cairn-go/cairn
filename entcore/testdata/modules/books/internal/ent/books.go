package ent

import (
	"context"
	"uuid"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/internal/domain"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/internal/ent/gen"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/internal/ent/gen/book"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/internal/ent/gen/review"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/shared"
	"github.com/cairn-go/cairn/uow"
)

// BookRepository implements the domain's interface of the same name.
type BookRepository struct {
	client *gen.Client
}

// NewBookRepository returns the repository on the module's client.
func NewBookRepository(client *gen.Client) *BookRepository {
	return &BookRepository{client: client}
}

// Get returns a book with its reviews.
func (r *BookRepository) Get(ctx context.Context, id uuid.UUID) (*domain.Book, error) {
	row, err := r.client.Book.Query().
		Where(book.ID(entcore.ID(id)), book.DeletedAtIsNil()).
		WithReviews(func(reviews *gen.ReviewQuery) { reviews.Order(review.ByID()) }).
		Only(ctx)
	if gen.IsNotFound(err) {
		return nil, notFound()
	}
	if err != nil {
		return nil, err
	}
	return toBook(row), nil
}

// GetList returns one page of the books, without their reviews.
func (r *BookRepository) GetList(ctx context.Context, sorting string, skipCount, maxResultCount int) ([]*domain.Book, int64, error) {
	order, err := entcore.Sort[book.OrderOption](sorting, "name", map[string]string{
		"name":      book.FieldName,
		"createdAt": book.FieldCreatedAt,
	})
	if err != nil {
		return nil, 0, err
	}
	query := r.client.Book.Query().Where(book.DeletedAtIsNil()).Order(order...)
	rows, total, err := entcore.Page(ctx, query, skipCount, maxResultCount)
	if err != nil {
		return nil, 0, err
	}
	books := make([]*domain.Book, 0, len(rows))
	for _, row := range rows {
		books = append(books, toBook(row))
	}
	return books, total, nil
}

// Insert adds a book with its reviews.
func (r *BookRepository) Insert(ctx context.Context, b *domain.Book) error {
	create := r.client.Book.Create().SetID(entcore.ID(b.ID())).SetName(b.Name())
	if err := entcore.SetAudit(create.Mutation(), &b.Audit); err != nil {
		return err
	}
	if err := create.Exec(ctx); err != nil {
		return refused(err)
	}
	if err := r.insertReviews(ctx, b, b.Reviews()); err != nil {
		return err
	}
	return uow.AddEvents(ctx, b.TakeEvents()...)
}

// Update saves a book and its new reviews.
func (r *BookRepository) Update(ctx context.Context, b *domain.Book) error {
	update := r.client.Book.UpdateOneID(entcore.ID(b.ID())).Where(book.DeletedAtIsNil()).SetName(b.Name())
	if err := entcore.SetAudit(update.Mutation(), &b.Audit); err != nil {
		return err
	}
	if err := update.Exec(ctx); err != nil {
		return refused(err)
	}

	stored, err := r.client.Review.Query().Where(review.BookID(entcore.ID(b.ID()))).IDs(ctx)
	if err != nil {
		return err
	}
	known := make(map[entcore.ID]bool, len(stored))
	for _, id := range stored {
		known[id] = true
	}
	var added []domain.Review
	for _, one := range b.Reviews() {
		if !known[entcore.ID(one.ID)] {
			added = append(added, one)
		}
	}
	if err := r.insertReviews(ctx, b, added); err != nil {
		return err
	}
	return uow.AddEvents(ctx, b.TakeEvents()...)
}

// Delete marks the row as deleted.
func (r *BookRepository) Delete(ctx context.Context, b *domain.Book) error {
	update := r.client.Book.UpdateOneID(entcore.ID(b.ID())).Where(book.DeletedAtIsNil())
	if err := entcore.SetSoftDelete(update.Mutation(), &b.Audit); err != nil {
		return err
	}
	if err := update.Exec(ctx); err != nil {
		return refused(err)
	}
	return uow.AddEvents(ctx, b.TakeEvents()...)
}

func (r *BookRepository) insertReviews(ctx context.Context, b *domain.Book, reviews []domain.Review) error {
	creates := make([]*gen.ReviewCreate, 0, len(reviews))
	for _, one := range reviews {
		creates = append(creates, r.client.Review.Create().
			SetID(entcore.ID(one.ID)).SetBookID(entcore.ID(b.ID())).SetText(one.Text))
	}
	return r.client.Review.CreateBulk(creates...).Exec(ctx)
}

// refused gives the module's own errors to the failures a user can cause.
func refused(err error) error {
	switch {
	case gen.IsNotFound(err):
		return notFound()
	case entcore.Violates(err, "books_books_name"):
		return apperror.New(apperror.Conflict, shared.CodeNameTaken, "another book has this name").Wrap(err)
	default:
		return err
	}
}

func notFound() error {
	return apperror.New(apperror.NotFound, shared.CodeBookNotFound, "there is no such book")
}

func toBook(row *gen.Book) *domain.Book {
	reviews := make([]domain.Review, 0, len(row.Edges.Reviews))
	for _, one := range row.Edges.Reviews {
		reviews = append(reviews, domain.Review{ID: uuid.UUID(one.ID), Text: one.Text})
	}
	return domain.RestoreBook(uuid.UUID(row.ID), row.Name, reviews, ddd.RestoreAudit(ddd.AuditState{
		CreatedAt: row.CreatedAt,
		CreatedBy: uuid.UUID(row.CreatedBy),
		UpdatedAt: row.UpdatedAt,
		UpdatedBy: uuid.UUID(row.UpdatedBy),
		DeletedAt: row.DeletedAt,
		DeletedBy: uuid.UUID(row.DeletedBy),
	}))
}
