// Command openapi writes the OpenAPI document of each module of Cairn next to its
// React package, for "make generate". Its arguments are the folders of these
// packages, such as cairn/modules/identity/ui. An application has a command like
// this one for its own modules.
package main

import (
	"log/slog"
	"os"

	"github.com/cairn-go/cairn/hosting"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("the documents were not written", "error", err)
		os.Exit(1)
	}
}

// run asks a host without any module of an application: it has those of Cairn.
func run(folders []string) error {
	return hosting.WriteDocuments(hosting.Application{}, folders...)
}
