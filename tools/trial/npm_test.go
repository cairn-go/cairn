package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheRegistryServesTheArchivesOfAVersion(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	archive := writeArchive(t, folder, "acme-kit-0.1.0.tgz", `{"name":"@acme/kit","version":"0.1.0","peerDependencies":{"react":"^19.0.0"}}`)
	writeArchive(t, folder, "acme-kit-0.0.9.tgz", `{"name":"@acme/kit","version":"0.0.9"}`)
	registry, err := readPackages(folder, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(registry)
	defer server.Close()
	registry.url = server.URL

	var known struct {
		Versions map[string]struct {
			PeerDependencies map[string]string
			Dist             struct{ Tarball, Integrity string }
		}
	}
	// As package managers write the name.
	if err := json.Unmarshal(get(t, server.URL+"/@acme%2fkit"), &known); err != nil {
		t.Fatal(err)
	}
	found := known.Versions["0.1.0"]
	if len(known.Versions) != 1 || found.PeerDependencies["react"] != "^19.0.0" || !strings.HasPrefix(found.Dist.Integrity, "sha512-") {
		t.Errorf("the registry knows %+v", known)
	}
	if !bytes.Equal(get(t, found.Dist.Tarball), archive) {
		t.Error("the registry gives another archive")
	}
}

func TestAFolderWithoutArchivesOfTheVersionIsRefused(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	if _, err := readPackages(folder, "0.1.0"); err == nil {
		t.Error("an empty folder was accepted")
	}
	writeArchive(t, folder, "acme-kit-0.1.0.tgz", `{"name":"@acme/kit","version":"0.0.9"}`)
	if _, err := readPackages(folder, "0.1.0"); err == nil {
		t.Error("an archive of another version was accepted")
	}
}

func get(t *testing.T, address string) []byte {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	_, err = body.ReadFrom(response.Body)
	if closeErr := response.Body.Close(); err != nil || closeErr != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s answered %d, %v", address, response.StatusCode, err)
	}
	return body.Bytes()
}

// writeArchive writes the archive of a package that only has a package.json.
func writeArchive(t *testing.T, folder, name, manifest string) []byte {
	t.Helper()
	var content bytes.Buffer
	zipped := gzip.NewWriter(&content)
	files := tar.NewWriter(zipped)
	if err := files.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o644, Size: int64(len(manifest))}); err != nil {
		t.Fatal(err)
	}
	if _, err := files.Write([]byte(manifest)); err != nil {
		t.Fatal(err)
	}
	if err := files.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zipped.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, name), content.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return content.Bytes()
}
