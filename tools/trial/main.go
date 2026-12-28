// Command trial tries Cairn as a stranger gets it, before a version exists: a published
// version cannot be taken back. It installs the Go module and the React packages in a copy
// of the sample application, tools/testdata/shop, outside of this repository and of its
// workspace; then it runs each tool, the checks and the tests of the application, starts it,
// and opens it in a browser:
//
//	go run ./tools/trial -version 0.0.0 -archives dist/archives
//
// The Go module is packed from the files of this repository, as a Go proxy would serve it,
// and the React packages are the archives of "make pack". Without -archives, both come from
// the public registries, for a version that is already published.
//
// It runs at the root of the repository, and needs Docker, Bun and Node.js. The application
// goes in a temporary folder, of a few hundred megabytes: TMPDIR says where. It is removed
// at the end, unless -keep is given.
//
// It is for Cairn's own repository.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	cairn  = "github.com/cairn-go/cairn"
	sample = "tools/testdata/shop"
)

func main() {
	version := flag.String("version", "0.0.0", "the version to try, without v")
	archives := flag.String("archives", "", "the folder of the packed React packages; without it, everything comes from the public registries")
	keep := flag.Bool("keep", false, "keep the application, to look at it")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, *version, *archives, *keep)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "trial:", err)
		os.Exit(1)
	}
	fmt.Println("\ntrial: the application works with Cairn", *version)
}

func run(ctx context.Context, version, archives string, keep bool) (err error) {
	repository, err := os.Getwd()
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "cairn-trial-")
	if err != nil {
		return err
	}
	if keep {
		fmt.Println("trial: everything stays in", work)
	} else {
		defer func() { err = errors.Join(err, os.RemoveAll(work)) }()
	}
	// Node.js looks for packages in the folders above, and would find those of Cairn.
	if within, err := filepath.Rel(repository, work); err != nil || !strings.HasPrefix(within, "..") {
		return errors.New("the temporary folder is inside the repository: set TMPDIR to another one")
	}

	from := publicRegistries()
	if archives != "" {
		local, err := packed(ctx, repository, archives, version, work)
		if err != nil {
			return err
		}
		defer local.close()
		from = local.source
	}
	app, err := newApplication(ctx, repository, filepath.Join(work, "shop"), version, from)
	if err != nil {
		return err
	}
	return app.try()
}
