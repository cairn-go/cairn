// Package httpapi is the HTTP API of greetings.
package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type greeting struct {
	Body struct {
		Text string `json:"text"`
	}
}

// Register adds the operations of the module.
func Register(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "greet", Method: http.MethodGet, Path: "/"},
		func(context.Context, *struct{}) (*greeting, error) {
			answer := new(greeting)
			answer.Body.Text = "Welcome to the shop"
			return answer, nil
		})
}
