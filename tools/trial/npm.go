package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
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
	manifest map[string]any
	version  string
	file     string
}

// readPackages reads the archives of a folder, which are all at this version.
func readPackages(folder, version string) (*npmRegistry, error) {
	paths, err := filepath.Glob(filepath.Join(folder, "*-"+version+".tgz"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("%s has no archive of the version %s", folder, version)
	}
	registry := &npmRegistry{packages: map[string]npmPackage{}, archives: map[string][]byte{}}
	for _, path := range paths {
		content, err := os.ReadFile(path) //nolint:gosec // the caller chooses the folder
		if err != nil {
			return nil, err
		}
		manifest, err := readManifest(content)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		name, _ := manifest["name"].(string)
		if found, _ := manifest["version"].(string); name == "" || found != version {
			return nil, fmt.Errorf("%s holds %q at the version %q, not %s", path, name, found, version)
		}
		file := filepath.Base(path)
		registry.packages[name] = npmPackage{manifest: manifest, version: version, file: file}
		registry.archives[file] = content
	}
	return registry, nil
}

// readManifest returns the package.json of an archive.
func readManifest(archive []byte) (map[string]any, error) {
	unzipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	files := tar.NewReader(unzipped)
	for {
		header, err := files.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("it has no package.json")
		}
		if err != nil {
			return nil, err
		}
		if header.Name == "package/package.json" {
			var manifest map[string]any
			err := json.NewDecoder(files).Decode(&manifest)
			return manifest, err
		}
	}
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
	sum := sha512.Sum512(n.archives[found.file])
	version := map[string]any{"dist": map[string]string{
		"tarball":   n.url + "/archives/" + url.PathEscape(found.file),
		"integrity": "sha512-" + base64.StdEncoding.EncodeToString(sum[:]),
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
