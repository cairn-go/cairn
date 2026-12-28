// Package greetings is a module without a table, nor an ent layer.
package greetings

import (
	"github.com/cairn-go/cairn/module"

	"example.test/shop/modules/greetings/internal/httpapi"
)

// Module is the module descriptor.
type Module struct{}

// Descriptor declares the module to the host.
func (Module) Descriptor() module.Descriptor {
	return module.Descriptor{Name: "greetings", Routes: httpapi.Register}
}
