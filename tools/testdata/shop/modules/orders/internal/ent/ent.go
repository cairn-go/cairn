// Package ent keeps the orders in PostgreSQL. Its folders gen and migrations are not
// here: the tests and the trial generate them.
package ent

import (
	"context"
	"database/sql"
	"embed"
	"io/fs"
	"uuid"

	"github.com/cairn-go/cairn/entcore"

	"example.test/shop/modules/orders/internal/domain"
	"example.test/shop/modules/orders/internal/ent/gen"
	"example.test/shop/modules/orders/internal/ent/gen/order"
)

//go:embed migrations
var files embed.FS

// Migrations are the module's SQL migrations.
func Migrations() (fs.FS, error) { return fs.Sub(files, "migrations") }

// OrderRepository implements the domain's interface of the same name.
type OrderRepository struct{ client *gen.Client }

var _ domain.OrderRepository = (*OrderRepository)(nil)

// NewOrderRepository returns the repository on this database.
func NewOrderRepository(db *sql.DB) *OrderRepository {
	return &OrderRepository{client: gen.NewClient(gen.Driver(entcore.NewDriver(db)))}
}

// GetList returns every order, the first one placed first.
func (r *OrderRepository) GetList(ctx context.Context) ([]*domain.Order, error) {
	rows, err := r.client.Order.Query().Order(order.ByID()).All(ctx)
	if err != nil {
		return nil, err
	}
	orders := make([]*domain.Order, 0, len(rows))
	for _, row := range rows {
		orders = append(orders, domain.RestoreOrder(uuid.UUID(row.ID), row.Reference))
	}
	return orders, nil
}

// Insert adds an order.
func (r *OrderRepository) Insert(ctx context.Context, added *domain.Order) error {
	return r.client.Order.Create().SetID(entcore.ID(added.ID())).SetReference(added.Reference()).Exec(ctx)
}
