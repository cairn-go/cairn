// Command entgen generates the ent code and the migrations of modules, from the ent
// schema of each. It runs at the root of a Go module, and is told where the modules
// are, as folders or patterns:
//
//	go tool entgen -name add_logo 'modules/*'
//	go tool entgen -check 'modules/*'
//
// The second one checks that what is committed is up to date. A module without an
// ent schema, or without a table in it, is left as it is. It needs Docker, for an
// empty PostgreSQL.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
)

func main() {
	check := flag.Bool("check", false, "write nothing, fail if something would change")
	name := flag.String("name", "changes", "name of the new migrations, such as add_book_cover")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: entgen [-check] [-name name] <folder or pattern of modules>...")
		flag.PrintDefaults()
	}
	flag.Parse()
	if err := run(flag.Args(), *name, *check); err != nil {
		slog.Error("entgen", "error", err)
		os.Exit(1)
	}
}

func run(places []string, name string, check bool) (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	modules, err := findModules(".", places)
	if err != nil {
		return err
	}
	if len(modules) == 0 {
		return nil
	}
	dev, stopDatabase, err := startDatabase(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stopDatabase()) }()

	var outdated []error
	for _, m := range modules {
		changed, err := m.generate(ctx, dev, name, check)
		if err != nil {
			return fmt.Errorf("%s: %w", m.dir, err)
		}
		for _, path := range changed {
			if check {
				outdated = append(outdated, fmt.Errorf("%s is not up to date", path))
				continue
			}
			slog.Info("entgen: changed", "path", path)
		}
	}
	if len(outdated) > 0 {
		return fmt.Errorf("generate them again, without -check: %w", errors.Join(outdated...))
	}
	return nil
}
