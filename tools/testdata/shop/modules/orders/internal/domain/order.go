// Package domain holds the orders.
package domain

import (
	"context"

	"example.test/shop/modules/orders/shared"
)

// An Order is what a customer bought.
type Order struct{ Reference string }

// Valid tells whether the reference is short enough.
func (o Order) Valid() bool { return len(o.Reference) <= shared.MaxReferenceLength }

// OrderRepository stores the orders.
type OrderRepository interface {
	Insert(ctx context.Context, order Order) error
}
