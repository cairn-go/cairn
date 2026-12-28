package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// The committed documents are the reference: the API clients are generated from them.
func TestEachModuleOfCairnGetsItsDocument(t *testing.T) {
	t.Parallel()
	for _, module := range []string{"account", "identity", "permission-management"} {
		t.Run(module, func(t *testing.T) {
			t.Parallel()
			folder := filepath.Join(t.TempDir(), module, "ui")
			if err := os.MkdirAll(folder, 0o750); err != nil {
				t.Fatal(err)
			}
			if err := run([]string{folder}); err != nil {
				t.Fatalf("write the document: %v", err)
			}
			want, err := fs.ReadFile(os.DirFS("../../modules"), module+"/ui/openapi.json")
			if err != nil {
				t.Fatal(err)
			}
			got, err := fs.ReadFile(os.DirFS(folder), "openapi.json")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("the document of %s is not the committed one: run \"make clients\"", module)
			}
		})
	}
}
