// Package drafts is a module with an ent layer that has no table yet.
package drafts

import "github.com/cairn-go/cairn/module"

// Module is the module descriptor.
type Module struct{}

// Descriptor declares the module to the host.
func (Module) Descriptor() module.Descriptor { return module.Descriptor{Name: "drafts"} }
