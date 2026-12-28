package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/cairn-go/cairn/tools/internal/archives"
)

// npmRegistry serves the archives of packages as the registry of npm does, for as much as an
// installation asks.
type npmRegistry struct {
	// packages are by name, and archives by the name of their file.
	packages map[string]npmPackage
	archives map[string][]byte
	// url is the address of the registry.
	url string
}

type npmPackage struct {
	manifest  map[string]any
	version   string
	file      string
	integrity string
}

// readPackages reads the archives of a folder, which are all at this version.
func readPackages(folder, version string) (*npmRegistry, error) {
	found, err := archives.Read(folder, version)
	if err != nil {
		return nil, err
	}
	registry := &npmRegistry{packages: map[string]npmPackage{}, archives: map[string][]byte{}}
	for _, one := range found {
		file := filepath.Base(one.Path)
		registry.packages[one.Name] = npmPackage{manifest: one.Manifest, version: version, file: file, integrity: one.Integrity()}
		registry.archives[file] = one.Content
	}
	return registry, nil
}

// ServeHTTP answers "/@scope%2fname" with what the registry knows of the package, and
// "/archives/file" with an archive.
func (n *npmRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if file, ok := strings.CutPrefix(r.URL.Path, "/archives/"); ok {
		if content, found := n.archives[file]; found {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(content)
			return
		}
	}
	found, ok := n.packages[strings.TrimPrefix(r.URL.Path, "/")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	version := map[string]any{"dist": map[string]string{
		"tarball":   n.url + "/archives/" + url.PathEscape(found.file),
		"integrity": found.integrity,
	}}
	for name, value := range found.manifest {
		version[name] = value
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"name":      found.manifest["name"],
		"dist-tags": map[string]string{"latest": found.version},
		"versions":  map[string]any{found.version: version},
	})
}
