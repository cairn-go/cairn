// Command release publishes a version of Cairn: the tag of the Go module, the React packages
// on npm, and the notes. The workflow release.yml runs it, once every check has passed:
//
//	go run ./tools/release check -version 0.1.0
//	go run ./tools/release publish -version 0.1.0 -archives dist/archives
//
// A version cannot be taken back: the Go module exists as soon as its tag is public, and npm
// never takes a number twice. So "check" first refuses a number that cannot be published, and
// "publish" makes sure that npm will take each package before it creates the tag. Run again
// on the same commit and the same archives, "publish" does what is missing. It refuses to
// give a number another content.
//
// "publish" runs in GitHub Actions, whose identity npm trusts: it needs no token of npm. The
// packages are those of the archives, and each must exist on npm with its trusted publisher.
//
// It is for Cairn's own repository.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || (args[0] != "check" && args[0] != "publish") {
		return errors.New("tell what to do: check or publish")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	number := flags.String("version", "", "the version, without v")
	folder := flags.String("archives", "dist/archives", "the folder of the packed React packages, for publish")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}

	changelog, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		return err
	}
	r := release{
		version:    *number,
		changelog:  string(changelog),
		repository: os.Getenv("GITHUB_REPOSITORY"),
		command:    command,
		npm: npm{
			registry:     "https://registry.npmjs.org",
			identityURL:  os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL"),
			identityAuth: os.Getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN"),
		},
		patience: 10 * time.Minute,
		pause:    10 * time.Second,
	}
	if args[0] == "check" {
		_, err := r.check(ctx)
		return err
	}
	return r.publish(ctx, *folder)
}

// command runs a command with this input, and returns what it writes.
func command(ctx context.Context, input, name string, args ...string) (string, error) {
	var out bytes.Buffer
	started := exec.CommandContext(ctx, name, args...) //nolint:gosec // the commands are written in this package
	started.Stdin, started.Stdout, started.Stderr = strings.NewReader(input), &out, os.Stderr
	if err := started.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %w", name, args[0], err)
	}
	return out.String(), nil
}
