// Package archives reads the npm packages that "make pack" writes.
package archives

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
	"os"
	"path/filepath"
)

// Package is an npm package in its archive.
type Package struct {
	Name     string
	Manifest map[string]any
	// Path is the file of the archive, and Content what it holds.
	Path    string
	Content []byte
}

// Integrity is the sum by which npm knows the archive.
func (p Package) Integrity() string {
	sum := sha512.Sum512(p.Content)
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

// Read reads the archives of a folder that are at this version, by the name of their file.
func Read(folder, version string) ([]Package, error) {
	paths, err := filepath.Glob(filepath.Join(folder, "*-"+version+".tgz"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("%s has no archive of the version %s", folder, version)
	}
	packages := make([]Package, 0, len(paths))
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
		packages = append(packages, Package{Name: name, Manifest: manifest, Path: path, Content: content})
	}
	return packages, nil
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
