// Package web serves the HTTP API of a host's modules with huma: each module's
// routes under its own prefix, errors as RFC 9457 documents, and the OpenAPI
// document with its page.
package web

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/cairn-go/cairn/module"
)

// APIPrefix is where the API is served, on the origin of the pages.
const APIPrefix = "/api"

// Config names the API in its OpenAPI document.
type Config struct {
	Title   string
	Version string
}

// RegisterModules serves the routes of the modules of app on mux, those of the
// module "books" under /api/books. The OpenAPI document is at /api/openapi.json
// and its page at /api/docs. It leaves out what the modules serve outside of
// the API: the host registers it with [module.Application.RegisterHandlers].
//
// It panics when a route cannot be served as declared, as [http.ServeMux] and
// huma do: a path or an operation id used twice, or an upload without a limit.
func RegisterModules(mux *http.ServeMux, config Config, app *module.Application) {
	api := newAPI(mux, config)
	app.RegisterRoutes(func(name string) huma.API { return moduleAPI(api, name) })
	writeDocuments(mux)
}

// writeDocuments asks for each form of the OpenAPI document once. huma writes
// them at their first request and keeps them, without a lock: two first requests
// at the same time would be a data race.
func writeDocuments(mux *http.ServeMux) {
	for _, name := range []string{"openapi.json", "openapi.yaml", "openapi-3.0.json", "openapi-3.0.yaml"} {
		mux.ServeHTTP(discard{}, &http.Request{Method: http.MethodGet, URL: &url.URL{Path: APIPrefix + "/" + name}})
	}
}

// discard is a response that nobody reads.
type discard struct{}

func (discard) Header() http.Header               { return http.Header{} }
func (discard) Write(content []byte) (int, error) { return len(content), nil }
func (discard) WriteHeader(int)                   {}

// ModuleDocument returns the OpenAPI document, in JSON, of the routes of one
// module alone. That module's client is generated from it. It panics as
// [RegisterModules] does.
func ModuleDocument(config Config, descriptor module.Descriptor) ([]byte, error) {
	api := newAPI(http.NewServeMux(), config)
	if descriptor.Routes != nil {
		descriptor.Routes(moduleAPI(api, descriptor.Name))
	}
	document, err := api.OpenAPI().MarshalJSON()
	if err != nil {
		return nil, fmt.Errorf("write the OpenAPI document of the module %s: %w", descriptor.Name, err)
	}
	return document, nil
}

func newAPI(mux *http.ServeMux, config Config) huma.API {
	useProblems()
	settings := huma.DefaultConfig(config.Title, config.Version)
	settings.Components.Schemas = huma.NewMapRegistry("#/components/schemas/", schemaName)
	// Without these, every body would carry a $schema link, seen by the clients.
	settings.CreateHooks = nil
	settings.SchemasPath = ""
	return humago.NewWithPrefix(mux, APIPrefix, settings)
}

// moduleAPI returns the part of api where the module of this name registers its
// routes.
func moduleAPI(api huma.API, name string) huma.API {
	prefix := "/" + name
	group := huma.NewGroup(api, prefix)
	group.UseSimpleModifier(func(operation *huma.Operation) {
		if operation.Path == prefix+"/" {
			// ServeMux would match every path below it.
			operation.Path = prefix
		}
		if operation.OperationID != "" {
			operation.OperationID = name + "-" + operation.OperationID
		}
		if len(operation.Tags) == 0 {
			operation.Tags = []string{name}
		}
		if operation.RequestBody != nil && operation.MaxBodyBytes <= 0 {
			// huma sets a default limit on every body but a multipart one.
			panic(fmt.Sprintf("web: %s %s takes a body without a limit: set MaxBodyBytes", operation.Method, operation.Path))
		}
	})
	return group
}
