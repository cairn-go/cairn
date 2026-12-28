// Package httpapi is the HTTP API of orders.
package httpapi

import (
	"context"
	"net/http"

	"github.com/cairn-go/cairn/ddd"
	"github.com/danielgtaylor/huma/v2"

	"example.test/shop/modules/orders/contracts"
)

type ordersOutput struct {
	Body ddd.ListResultDto[contracts.OrderDto]
}

type createInput struct {
	Body contracts.CreateOrderDto
}

type orderOutput struct {
	Body contracts.OrderDto
}

// Routes registers the module's operations.
func Routes(orders contracts.OrderAppService) func(huma.API) {
	return func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "get-list", Method: http.MethodGet, Path: "/"},
			func(ctx context.Context, _ *struct{}) (*ordersOutput, error) {
				list, err := orders.GetList(ctx)
				if err != nil {
					return nil, err
				}
				return &ordersOutput{Body: list}, nil
			})
		huma.Register(api, huma.Operation{OperationID: "create", Method: http.MethodPost, Path: "/", DefaultStatus: http.StatusCreated},
			func(ctx context.Context, input *createInput) (*orderOutput, error) {
				order, err := orders.Create(ctx, input.Body)
				if err != nil {
					return nil, err
				}
				return &orderOutput{Body: order}, nil
			})
	}
}
