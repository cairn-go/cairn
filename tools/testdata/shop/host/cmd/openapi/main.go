// Command openapi writes the OpenAPI documents of the shop's modules.
package main

import (
	"log"
	"os"

	"github.com/cairn-go/cairn/web/openapi"

	"example.test/shop/host"
)

func main() {
	modules, err := host.Modules()
	if err != nil {
		log.Fatal(err)
	}
	if err := openapi.WriteDocuments(os.Args[1:], modules...); err != nil {
		log.Fatal(err)
	}
}
