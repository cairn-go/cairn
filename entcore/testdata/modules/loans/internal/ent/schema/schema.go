// Package schema is the ent schema of loans.
package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/entcore/testdata/modules/loans/shared"
)

const prefix = "loans_"

// Loan is a book lent to someone.
type Loan struct{ ent.Schema }

// Annotations names the table.
func (Loan) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: prefix + "loans"}}
}

// Mixin adds the audit columns.
func (Loan) Mixin() []ent.Mixin { return []ent.Mixin{entcore.Audit{}} }

// Fields are the loan's own columns.
func (Loan) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", entcore.ID{}).Immutable(),
		// The book is another module's: an id, without an edge.
		field.UUID("book_id", entcore.ID{}).Immutable(),
		field.String("borrower").MaxRuneLen(shared.MaxBorrowerLength),
	}
}

// Indexes make a book lent once at a time.
func (Loan) Indexes() []ent.Index {
	return []ent.Index{index.Fields("book_id").Unique().StorageKey(prefix + "loans_book_id")}
}
