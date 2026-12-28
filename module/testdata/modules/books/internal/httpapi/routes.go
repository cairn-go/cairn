// Package httpapi serves books over HTTP.
package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/module/testdata/modules/books/contracts"
)

type titlesOutput struct {
	Body []string `nullable:"false"`
}

type createInput struct {
	Body contracts.CreateBookDto
}

type bookOutput struct {
	Body contracts.BookDto
}

// Routes registers the module's operations.
func Routes(catalog contracts.CatalogAppService) func(huma.API) {
	return func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "list-titles", Method: http.MethodGet, Path: "/titles"},
			func(ctx context.Context, _ *struct{}) (*titlesOutput, error) {
				titles, err := catalog.Titles(ctx)
				if err != nil {
					return nil, err
				}
				return &titlesOutput{Body: titles}, nil
			})
		huma.Register(api, huma.Operation{OperationID: "create", Method: http.MethodPost, Path: "/", DefaultStatus: http.StatusCreated},
			func(ctx context.Context, input *createInput) (*bookOutput, error) {
				book, err := catalog.Create(ctx, input.Body)
				if err != nil {
					return nil, err
				}
				return &bookOutput{Body: book}, nil
			})
	}
}
