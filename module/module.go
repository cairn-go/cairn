// Package module is Cairn's module system. A module describes what it brings to
// a host; the host builds its modules, lists them in order and wires them step
// by step:
//
//	identity, err := identity.New(identity.Config{…})
//	loans, err := loans.New(loans.Config{Users: identity.UserIntegration(), …})
//	app, err := module.Compose(identity, loans)
//	app.RegisterRoutes(…)
//	app.RegisterHandlers(mux)
//	app.SubscribeHandlers(bus)
//	err = app.Seed(ctx)
package module

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/events"
)

// A Module is what a host is made of. The type at a module's root implements it,
// built by a constructor that takes the module's options and the contracts it
// uses from other modules.
type Module interface {
	Descriptor() Descriptor
}

// A Descriptor declares a module to its host. Only the name is required: a
// module leaves out what it does not have.
type Descriptor struct {
	// Name identifies the module in its host, as in "permission-management".
	Name string
	// Permissions are the definitions of the module's contracts.
	Permissions []authorization.PermissionGroup
	// Migrations holds the module's SQL migrations, at its root.
	Migrations fs.FS
	// Routes registers the module's operations, with paths relative to the
	// module's own prefix. It only registers: it also runs to produce the
	// module's OpenAPI document, where there is no database.
	Routes func(api huma.API)
	// Handlers serves what is not part of the API, such as the addresses that a
	// browser visits to sign in, with complete patterns: "GET /auth/login". They
	// have no current user, and answer their errors themselves. Like Routes, it only
	// registers.
	Handlers func(mux *http.ServeMux)
	// EventHandlers subscribes the module's handlers with [events.Subscribe].
	EventHandlers func(bus *events.Bus)
	// Seeders run in this order, after those of the modules listed before.
	Seeders []Seeder
}

// A Seeder creates data that its module needs to work, such as a role. It runs
// each time the host migrates, so it first looks for what it would create.
type Seeder func(ctx context.Context) error

// An Application is the modules of a host, in the order the host lists them.
// Each of its methods wires one kind of declaration, through every module in
// that order. What needs more than the declaration, such as applying
// migrations, reads it from Modules.
type Application struct {
	modules []Descriptor
}

// Compose puts a host's modules together. A module comes after those it uses.
// It fails when a module has no name, or the name of another one, but cannot see
// a wrong order, nor a module that others use and the host left out.
func Compose(modules ...Module) (*Application, error) {
	app := &Application{modules: make([]Descriptor, 0, len(modules))}
	seen := make(map[string]bool, len(modules))
	for i, m := range modules {
		descriptor := m.Descriptor()
		if descriptor.Name == "" {
			return nil, fmt.Errorf("module %d of the host has no name", i+1)
		}
		if seen[descriptor.Name] {
			return nil, fmt.Errorf("the host has two modules named %s", descriptor.Name)
		}
		seen[descriptor.Name] = true
		app.modules = append(app.modules, descriptor)
	}
	return app, nil
}

// Modules returns what each module declares.
func (a *Application) Modules() []Descriptor {
	return slices.Clone(a.modules)
}

// RegisterRoutes registers the routes of each module on the API that apiFor
// returns for its name, which gives the module its prefix.
func (a *Application) RegisterRoutes(apiFor func(module string) huma.API) {
	for i := range a.modules {
		if m := &a.modules[i]; m.Routes != nil {
			m.Routes(apiFor(m.Name))
		}
	}
}

// RegisterHandlers serves on mux what each module has outside of the API. As
// [http.ServeMux] does, it panics when two modules have the same pattern.
func (a *Application) RegisterHandlers(mux *http.ServeMux) {
	for i := range a.modules {
		if m := &a.modules[i]; m.Handlers != nil {
			m.Handlers(mux)
		}
	}
}

// SubscribeHandlers subscribes the event handlers of each module to bus.
func (a *Application) SubscribeHandlers(bus *events.Bus) {
	for i := range a.modules {
		if m := &a.modules[i]; m.EventHandlers != nil {
			m.EventHandlers(bus)
		}
	}
}

// Seed runs the seeders of each module and stops at the first failure. The host
// calls it in a unit of work, so that a failure leaves nothing behind.
func (a *Application) Seed(ctx context.Context) error {
	for i := range a.modules {
		m := &a.modules[i]
		for _, seed := range m.Seeders {
			if err := seed(ctx); err != nil {
				return fmt.Errorf("seed the module %s: %w", m.Name, err)
			}
		}
	}
	return nil
}
