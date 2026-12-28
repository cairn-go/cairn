package openapi_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/web/openapi"
)

// serving is a module of this name with one operation, "list".
type serving string

func (s serving) Descriptor() module.Descriptor {
	return module.Descriptor{Name: string(s), Routes: func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "list", Method: http.MethodGet, Path: "/"},
			func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
	}}
}

// silent is a module without routes.
type silent string

func (s silent) Descriptor() module.Descriptor { return module.Descriptor{Name: string(s)} }

func TestEachPackageGetsTheDocumentOfItsOwnModule(t *testing.T) {
	t.Parallel()
	books, loans := uiFolder(t, "books"), uiFolder(t, "loans")

	if err := openapi.WriteDocuments([]string{books, loans}, serving("loans"), serving("books"), silent("audit")); err != nil {
		t.Fatalf("WriteDocuments: %v", err)
	}

	for folder, path := range map[string]string{books: "/books", loans: "/loans"} {
		content, err := fs.ReadFile(os.DirFS(folder), "openapi.json")
		if err != nil {
			t.Fatalf("read the document: %v", err)
		}
		var document struct {
			Paths map[string]any `json:"paths"`
		}
		if err := json.Unmarshal(content, &document); err != nil {
			t.Fatalf("decode the document: %v", err)
		}
		if _, ok := document.Paths[path]; !ok || len(document.Paths) != 1 {
			t.Errorf("the document in %s has the paths %v, want only %s", folder, document.Paths, path)
		}
		// Committed and reviewed: one line would show no useful difference.
		if !strings.Contains(string(content), "\n  \"paths\"") || !strings.HasSuffix(string(content), "}\n") {
			t.Errorf("the document in %s is not indented text", folder)
		}
	}
}

func TestAPackageWithoutADocumentIsRefused(t *testing.T) {
	t.Parallel()
	for name, folder := range map[string]string{
		"module the host does not list": uiFolder(t, "members"),
		"module without routes":         uiFolder(t, "audit"),
		"missing folder":                filepath.Join(t.TempDir(), "books", "ui"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := openapi.WriteDocuments([]string{folder}, serving("books"), silent("audit"))
			if err == nil || !strings.Contains(err.Error(), folder) {
				t.Errorf("got error %v, want one naming %s", err, folder)
			}
		})
	}
}

func uiFolder(t *testing.T, name string) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), name, "ui")
	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatalf("create the folder: %v", err)
	}
	return folder
}
