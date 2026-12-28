// Command openapi writes the OpenAPI documents of the sample modules, as a
// host's command does for its modules: "make generate" runs both.
package main

import (
	"log"
	"os"

	"github.com/cairn-go/cairn/module/testdata/modules/books"
	"github.com/cairn-go/cairn/web/openapi"
)

func main() {
	sample, err := books.New(books.Config{FirstTitles: []string{"Emma"}})
	if err != nil {
		log.Fatal(err)
	}
	if err := openapi.WriteDocuments(os.Args[1:], sample); err != nil {
		log.Fatal(err)
	}
}
