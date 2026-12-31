// Command openapi writes the OpenAPI documents of the shop's modules.
package main

import (
	"log"
	"os"

	"github.com/cairn-go/cairn/hosting"

	"example.test/shop/host"
)

func main() {
	if err := hosting.WriteDocuments(host.Application(), os.Args[1:]...); err != nil {
		log.Fatal(err)
	}
}
