// Package host puts the modules of the shop together.
package host

import (
	"github.com/cairn-go/cairn/module"

	"example.test/shop/modules/drafts"
	"example.test/shop/modules/greetings"
	"example.test/shop/modules/orders"
)

// Modules builds the modules of the host.
func Modules() ([]module.Module, error) {
	ownOrders, err := orders.New()
	if err != nil {
		return nil, err
	}
	return []module.Module{ownOrders, greetings.Module{}, drafts.Module{}}, nil
}
