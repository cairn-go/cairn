// Package application holds the use cases of orders.
package application

import (
	"context"
	"uuid"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/uow"

	"example.test/shop/modules/orders/contracts"
	"example.test/shop/modules/orders/internal/domain"
)

// OrderAppService implements the contract of the same name.
type OrderAppService struct {
	orders  domain.OrderRepository
	checker authorization.Checker
	uow     *uow.Runner
}

var _ contracts.OrderAppService = (*OrderAppService)(nil)

// NewOrderAppService returns the service.
func NewOrderAppService(orders domain.OrderRepository, checker authorization.Checker, runner *uow.Runner) *OrderAppService {
	return &OrderAppService{orders: orders, checker: checker, uow: runner}
}

// GetList returns every order.
func (s *OrderAppService) GetList(ctx context.Context) (ddd.ListResultDto[contracts.OrderDto], error) {
	if err := authorization.Require(ctx, s.checker, contracts.PermissionOrders); err != nil {
		return ddd.ListResultDto[contracts.OrderDto]{}, err
	}
	orders, err := s.orders.GetList(ctx)
	if err != nil {
		return ddd.ListResultDto[contracts.OrderDto]{}, err
	}
	dtos := make([]contracts.OrderDto, 0, len(orders))
	for _, order := range orders {
		dtos = append(dtos, contracts.OrderDto{Reference: order.Reference()})
	}
	return ddd.NewListResultDto(dtos), nil
}

// Create places an order.
func (s *OrderAppService) Create(ctx context.Context, input contracts.CreateOrderDto) (contracts.OrderDto, error) {
	if err := authorization.Require(ctx, s.checker, contracts.PermissionOrders); err != nil {
		return contracts.OrderDto{}, err
	}
	order, err := domain.NewOrder(uuid.NewV7(), input.Reference)
	if err != nil {
		return contracts.OrderDto{}, err
	}
	if err := s.uow.Do(ctx, func(ctx context.Context) error { return s.orders.Insert(ctx, order) }); err != nil {
		return contracts.OrderDto{}, err
	}
	return contracts.OrderDto{Reference: order.Reference()}, nil
}
