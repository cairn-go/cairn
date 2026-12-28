// Package ent keeps the orders in PostgreSQL. Its folders gen and migrations are not
// here: the tests generate them.
package ent

import (
	"context"
	"embed"
	"io/fs"

	"example.test/shop/modules/orders/internal/domain"
	"example.test/shop/modules/orders/internal/ent/gen"
)

//go:embed migrations
var files embed.FS

// Migrations are the module's SQL migrations.
func Migrations() (fs.FS, error) { return fs.Sub(files, "migrations") }

// OrderRepository implements the domain's interface of the same name.
type OrderRepository struct{ client *gen.Client }

// Insert adds an order.
func (r OrderRepository) Insert(ctx context.Context, order domain.Order) error {
	return r.client.Order.Create().SetReference(order.Reference).Exec(ctx)
}
