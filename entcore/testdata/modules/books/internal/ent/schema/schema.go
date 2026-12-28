// Package schema is the ent schema of books, from which "make generate" writes
// the package gen and the migrations.
package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/shared"
)

// prefix starts the name of every table and index of the module.
const prefix = "books_"

// Book is the root of the aggregate.
type Book struct{ ent.Schema }

// Annotations names the table.
func (Book) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: prefix + "books"}}
}

// Mixin adds the columns of ddd.Audit.
func (Book) Mixin() []ent.Mixin {
	return []ent.Mixin{entcore.Audit{}, entcore.SoftDelete{}}
}

// Fields are the book's own columns.
func (Book) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", entcore.ID{}).Immutable(),
		field.String("name").MaxRuneLen(shared.MaxNameLength),
	}
}

// Edges lead to the children, inside the aggregate only.
func (Book) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("reviews", Review.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
	}
}

// Indexes make a name unique among the live books.
func (Book) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("name").Unique().
			StorageKey(prefix + "books_name").
			Annotations(entsql.IndexWhere("deleted_at IS NULL")),
	}
}

// Review is a child of Book.
type Review struct{ ent.Schema }

// Annotations names the table.
func (Review) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: prefix + "reviews"}}
}

// Fields are the review's columns.
func (Review) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", entcore.ID{}).Immutable(),
		field.UUID("book_id", entcore.ID{}).Immutable(),
		field.String("text").MaxRuneLen(shared.MaxReviewLength).Immutable(),
	}
}

// Edges lead back to the root.
func (Review) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("book", Book.Type).Ref("reviews").Field("book_id").Unique().Required().Immutable(),
	}
}

// Indexes serve the loading of a book's reviews.
func (Review) Indexes() []ent.Index {
	return []ent.Index{index.Fields("book_id").StorageKey(prefix + "reviews_book_id")}
}
