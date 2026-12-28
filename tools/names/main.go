// Command names checks that the files of a folder hold nothing private: neither the
// number of a ticket or of a user story, which a reader of Cairn cannot open, nor a name
// that it is told to refuse, whatever its case. It reads what Git holds or would add,
// the names of the files included:
//
//	go run ./tools/names .
//
// The names to refuse are private too, so none is written here. They come one per line,
// from a file or from the environment, which suits a secret of the CI; from both, they add
// up:
//
//	go run ./tools/names -refused ../names.txt .
//	REFUSED_NAMES="$NAMES" go run ./tools/names .
//
// Without a list, it says so and checks the rest. A list that is given but holds no name,
// or cannot be read, is an error. What it prints never holds a name of the list: it gives
// the file and the line.
//
// It is for Cairn's own repository.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

// refusedVariable is the environment variable that may hold the names to refuse.
const refusedVariable = "REFUSED_NAMES"

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.LookupEnv, os.Stderr))
}

// run returns the exit code of the command, and writes what it says to out.
func run(ctx context.Context, args []string, lookup func(name string) (string, bool), out io.Writer) int {
	// Nobody is left to tell that a message could not be written.
	say := func(message any) { _, _ = fmt.Fprintln(out, message) }

	flags := flag.NewFlagSet("names", flag.ContinueOnError)
	flags.SetOutput(out)
	var lists []string
	flags.Func("refused", "a file of names to refuse, one per line; may be repeated", func(path string) error {
		lists = append(lists, path)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 {
		say("names: tell which folder to check")
		return 2
	}

	names, err := gather(lists, lookup)
	if err != nil {
		say(fmt.Errorf("names: %w", err))
		return 1
	}
	if len(names) == 0 {
		say("names: no list of names to refuse was given, only the rest is checked")
	}
	refused := refusing(names...)
	violations, err := Check(ctx, flags.Arg(0), refused)
	if err != nil {
		say("names: " + refused.hide(err.Error()))
		return 1
	}
	for _, violation := range violations {
		say(violation)
	}
	if len(violations) > 0 {
		return 1
	}
	return 0
}

// gather returns the names of these files and of the environment, none when neither is
// given.
func gather(files []string, lookup func(name string) (string, bool)) ([]string, error) {
	var names []string
	for _, path := range files {
		content, err := os.ReadFile(path) //nolint:gosec // whoever runs the command chooses the file
		if err != nil {
			return nil, fmt.Errorf("read the names to refuse: %w", err)
		}
		found, err := readNames(string(content))
		if err != nil {
			return nil, fmt.Errorf("read the names to refuse in %s: %w", path, err)
		}
		names = append(names, found...)
	}
	if list, given := lookup(refusedVariable); given {
		found, err := readNames(list)
		if err != nil {
			return nil, fmt.Errorf("read the names to refuse in %s: %w", refusedVariable, err)
		}
		names = append(names, found...)
	}
	return names, nil
}
