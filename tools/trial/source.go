package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// A source is where the application gets Cairn from. Nothing else in the trial depends on it.
type source struct {
	// environment is what the go command needs to find Cairn.
	environment []string
	// npmrc is what a package manager needs, in the application's .npmrc.
	npmrc string
}

// publicRegistries need no setting: this is what everybody has.
func publicRegistries() source { return source{} }

// localRegistries serve this repository, as the public ones will.
type localRegistries struct {
	source
	npm *httptest.Server
}

func (l localRegistries) close() { l.npm.Close() }

// packed serves the Go module of repository and the archives of its React packages, all at
// this version. It keeps its files in work.
func packed(ctx context.Context, repository, archives, version, work string) (localRegistries, error) {
	proxy := filepath.Join(work, "proxy")
	left, err := writeProxy(ctx, repository, proxy, cairn, "v"+version)
	if err != nil {
		return localRegistries{}, fmt.Errorf("pack the Go module: %w", err)
	}
	fmt.Println("trial: the archive of the Go module leaves out:")
	for _, file := range left {
		fmt.Println("  ", file)
	}

	packages, err := readPackages(archives, version)
	if err != nil {
		return localRegistries{}, fmt.Errorf("read the archives of the React packages: %w", err)
	}
	// Bun keeps what it downloads by registry: at an address of its own, a trial does not
	// find the packages of another one.
	place := "/" + rand.Text()
	npm := httptest.NewServer(http.StripPrefix(place, packages))
	packages.url = npm.URL + place

	out, err := exec.CommandContext(ctx, "go", "env", "GOPROXY", "GOMODCACHE").Output()
	if err != nil {
		npm.Close()
		return localRegistries{}, err
	}
	others, cache, ok := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if !ok {
		npm.Close()
		return localRegistries{}, errors.New("go env gave no module cache")
	}
	// The downloads of the module cache are laid out as a proxy: the other modules come from
	// there when they can. Cairn itself must not go in that cache, where another trial, or
	// the version that is published later under this number, would find it.
	downloads := filepath.Join(cache, "cache", "download")
	return localRegistries{npm: npm, source: source{
		environment: []string{
			"GOPROXY=" + strings.Join([]string{"file://" + proxy, "file://" + downloads, others}, ","),
			"GOMODCACHE=" + filepath.Join(work, "modules"),
			// So that the cache can be removed, and that what is compiled does not depend on
			// where it is: the next trial compiles less.
			"GOFLAGS=-modcacherw -trimpath",
			// The public checksum database cannot know a version that is not published. The
			// other modules are still checked.
			"GONOSUMDB=" + cairn, "GONOPROXY=none",
		},
		npmrc: "@cairn-go:registry=" + npm.URL + place + "/\n",
	}}, nil
}

// isolated is the environment of this process, without what would lead back to Cairn's
// repository, and with these variables.
func isolated(variables ...string) []string {
	return append(append(os.Environ(), "GOWORK=off"), variables...)
}
