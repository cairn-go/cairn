// Command openapi writes the OpenAPI documents of the shop's modules.
package main

import (
	"database/sql"
	"log"
	"log/slog"
	"os"

	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/modules/account"
	"github.com/cairn-go/cairn/web/openapi"

	"example.test/shop/host"
)

func main() {
	// The modules are only asked for their routes: they do not use the database.
	services, err := host.NewServices(new(sql.DB), events.NewBus(), account.SignInConfig{}, slog.Default())
	if err != nil {
		log.Fatal(err)
	}
	modules, err := host.Modules(services)
	if err != nil {
		log.Fatal(err)
	}
	if err := openapi.WriteDocuments(os.Args[1:], modules...); err != nil {
		log.Fatal(err)
	}
}
