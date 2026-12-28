// Package middleware guards HTTP operations with permissions. It is apart from
// authorization, so that the layers that define and check permissions do not
// depend on huma.
package middleware

import (
	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/authorization"
)

// RequirePermission returns a middleware that runs an operation of api only for
// a user who holds a permission, before its input is read. Otherwise the answer
// is the error of [authorization.Require], written as one that a handler
// returns: api is one of cairn/web, which keeps the text of an unexpected error
// on the server.
//
// It goes in the Middlewares of one operation, or in the UseMiddleware of a
// group. The application service still checks: other modules call it without
// HTTP.
func RequirePermission(api huma.API, checker authorization.Checker, name string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if err := authorization.Require(ctx.Context(), checker, name); err != nil {
			// huma has already reported a failure to write the answer.
			_ = huma.WriteErr(api, ctx, apperror.HTTPStatus(err), "the permission check did not pass", err)
			return
		}
		next(ctx)
	}
}
