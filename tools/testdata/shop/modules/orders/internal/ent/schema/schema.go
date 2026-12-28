// Package schema is the ent schema of orders.
package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"

	"github.com/cairn-go/cairn/entcore"

	"example.test/shop/modules/orders/shared"
)

// Order is an order.
type Order struct{ ent.Schema }

// Annotations names the table.
func (Order) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "orders_orders"}}
}

// Fields are the columns.
func (Order) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", entcore.ID{}).Immutable(),
		field.String("reference").MaxRuneLen(shared.MaxReferenceLength),
	}
}
