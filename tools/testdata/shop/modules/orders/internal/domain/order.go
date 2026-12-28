// Package domain holds the orders.
package domain

import (
	"context"
	"uuid"

	"github.com/cairn-go/cairn/validation"

	"example.test/shop/modules/orders/shared"
)

// An Order is what a customer bought.
type Order struct {
	id        uuid.UUID
	reference string
}

// NewOrder returns an order; it needs a reference.
func NewOrder(id uuid.UUID, reference string) (*Order, error) {
	reference, err := validation.Required(reference, "reference", shared.MaxReferenceLength)
	if err != nil {
		return nil, err
	}
	return &Order{id: id, reference: reference}, nil
}

// RestoreOrder returns an order that the repository has kept.
func RestoreOrder(id uuid.UUID, reference string) *Order {
	return &Order{id: id, reference: reference}
}

// ID identifies the order.
func (o *Order) ID() uuid.UUID { return o.id }

// Reference is what the customer knows the order by.
func (o *Order) Reference() string { return o.reference }

// OrderRepository stores the orders.
type OrderRepository interface {
	GetList(ctx context.Context) ([]*Order, error)
	Insert(ctx context.Context, order *Order) error
}
