// Package contracts holds the application contracts of orders.
package contracts

import (
	"context"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/ddd"
)

// PermissionOrders is to place orders and to see them.
const PermissionOrders = "Orders.Orders"

// Permissions are the permission definitions of the module.
func Permissions() []authorization.PermissionGroup {
	return []authorization.PermissionGroup{{
		Name:        "Orders",
		Permissions: []authorization.Permission{{Name: PermissionOrders}},
	}}
}

// OrderAppService places orders and lists them.
type OrderAppService interface {
	GetList(ctx context.Context) (ddd.ListResultDto[OrderDto], error)
	Create(ctx context.Context, input CreateOrderDto) (OrderDto, error)
}

// OrderDto is an order.
type OrderDto struct {
	Reference string `json:"reference"`
}

// CreateOrderDto places an order.
type CreateOrderDto struct {
	Reference string `json:"reference" minLength:"1" maxLength:"20"`
}
