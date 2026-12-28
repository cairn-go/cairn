// Package host says what the shop has of its own. Cairn does the rest, which every host does.
package host

import (
	"github.com/cairn-go/cairn/hosting"
	"github.com/cairn-go/cairn/module"

	"example.test/shop/modules/drafts"
	"example.test/shop/modules/greetings"
	"example.test/shop/modules/orders"
)

// Application is the shop.
func Application() hosting.Application {
	return hosting.Application{Title: "Shop", Modules: modules}
}

// modules builds the modules of the shop, each one after those it uses.
func modules(services hosting.Services) ([]module.Module, error) {
	ownOrders, err := orders.New(orders.Config{DB: services.DB, UnitOfWork: services.UnitOfWork, Checker: services.Checker})
	if err != nil {
		return nil, err
	}
	folder, err := services.Settings.Require("PAGES")
	if err != nil {
		return nil, err
	}
	return []module.Module{ownOrders, greetings.Module{}, drafts.Module{}, pages{folder: folder}}, nil
}
