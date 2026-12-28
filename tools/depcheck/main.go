// Command depcheck checks the architecture of an application, or of Cairn itself:
// which layer, module and part may import which. Go's internal directories already
// keep a module's layers from the other modules; this check covers the rest.
//
// It runs at the root of a Go module, and is told where things are:
//
//	go tool depcheck -framework example.com/cairn -modules modules -host host -tools tools
//
// The layers of a module, and what each may import, are Cairn's rules and not
// settings.
//
// It reads the files the go command selects for the current platform without
// build tags: do not hide code behind a build tag.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	var layout Layout
	flag.StringVar(&layout.Framework, "framework", "", "where Cairn is: its import path, or its folder in Cairn's own repository")
	places := func(name string, to *[]string, usage string) {
		flag.Func(name, usage+"; may be repeated", func(place string) error {
			*to = append(*to, place)
			return nil
		})
	}
	places("modules", &layout.Modules, "a folder that holds modules, one folder each")
	places("host", &layout.Hosts, "the folder of a host")
	places("tools", &layout.Tools, "the folder of the repository's own tools")
	places("test-only", &layout.TestOnly, "a package that only test files may import, such as tools/fake/...")
	flag.Parse()
	if flag.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "depcheck: unexpected argument:", flag.Arg(0))
		os.Exit(2)
	}
	violations, err := Check(".", layout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "depcheck:", err)
		os.Exit(1)
	}
	for _, violation := range violations {
		fmt.Fprintln(os.Stderr, violation)
	}
	if len(violations) > 0 {
		os.Exit(1)
	}
}
