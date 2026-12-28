package web_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/web"
)

func TestAFileOfAUserIsServedAsNothingElse(t *testing.T) {
	t.Parallel()
	const content = "<script>alert(1)</script>"
	host := serve(t, func() (first, second declared) {
		covers := func(name string, versioned bool) declared {
			return declared{Name: name, Routes: func(api huma.API) {
				huma.Register(api, huma.Operation{
					OperationID: "get-cover", Method: http.MethodGet, Path: "/cover",
					Responses: web.FileResponses("The cover", "image/png", "image/webp"),
				}, func(context.Context, *struct{}) (*web.FileOutput, error) {
					return web.NewFileOutput([]byte(content), "image/png", versioned), nil
				})
			}}
		}
		return covers("books", false), covers("loans", true)
	})

	for path, cacheControl := range map[string]string{
		"/api/books/cover": "private, no-cache",
		"/api/loans/cover": "private, max-age=31536000, immutable",
	} {
		response := call(t, host, http.MethodGet, path, "")
		if response.Code != http.StatusOK || response.Body.String() != content {
			t.Errorf("GET %s answered %d %s", path, response.Code, response.Body)
		}
		for name, want := range map[string]string{
			"Content-Type":            "image/png",
			"X-Content-Type-Options":  "nosniff",
			"Content-Security-Policy": "default-src 'none'; sandbox",
			"Cache-Control":           cacheControl,
		} {
			if got := response.Header().Get(name); got != want {
				t.Errorf("GET %s: %s is %q, want %q", path, name, got, want)
			}
		}
	}

	documented := parse(t, call(t, host, http.MethodGet, "/api/openapi.json", "").Body.Bytes()).
		Paths["/books/cover"]["get"].Responses["200"].Content
	for _, contentType := range []string{"image/png", "image/webp"} {
		if got := documented[contentType].Schema["format"]; got != "binary" {
			t.Errorf("%s is documented as %v, want binary", contentType, got)
		}
	}
	if len(documented) != 2 {
		t.Errorf("%d types are documented, want 2", len(documented))
	}
}
