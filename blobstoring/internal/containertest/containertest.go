// Package containertest holds the behaviour that every provider of blob storing
// must have, as tests that each of them runs.
package containertest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/cairn-go/cairn/blobstoring"
)

// Run tests the containers of a provider. newContainer makes the container of
// the given name; the same name gives the same blobs.
func Run(t *testing.T, newContainer func(t *testing.T, name string) blobstoring.Container) {
	tests := map[string]func(*testing.T, blobstoring.Container){
		"a saved blob is read back":              readsBack,
		"a taken name is refused":                refusesTakenName,
		"a missing blob is not found":            missingBlob,
		"a deleted blob is gone":                 deletes,
		"a folder is not a blob":                 folder,
		"an invalid name is refused":             refusesInvalidNames,
		"nothing happens once the context ended": refusesEndedContext,
		"blobs are saved at the same time":       savesConcurrently,
	}
	number := 0
	for name, test := range tests {
		container := newContainer(t, fmt.Sprintf("test-%d", number))
		number++
		t.Run(name, func(t *testing.T) { test(t, container) })
	}

	t.Run("containers do not share their blobs", func(t *testing.T) {
		first, second := newContainer(t, "first"), newContainer(t, "second")
		save(t, first, "blob", []byte("first"))
		wantExists(t, second, "blob", false)

		save(t, second, "blob", []byte("second"))
		wantContent(t, first, "blob", []byte("first"))

		remove(t, second, "blob")
		wantContent(t, newContainer(t, "first"), "blob", []byte("first"))
	})
}

func readsBack(t *testing.T, container blobstoring.Container) {
	binary := make([]byte, 1<<20)
	for i := range binary {
		binary[i] = byte(i % 251)
	}
	for name, content := range map[string][]byte{
		"blob":                     []byte("content"),
		"blob.txt":                 []byte("content"),
		"folder/blob":              []byte("content"),
		"folder/other/blob":        []byte("content"),
		"Zoé & co/100% n#1?+=.png": []byte("content"),
		"empty":                    {},
		"binary":                   binary,
	} {
		save(t, container, name, content)
		wantExists(t, container, name, true)
		wantContent(t, container, name, content)
	}
}

func refusesTakenName(t *testing.T, container blobstoring.Container) {
	save(t, container, "folder/blob", []byte("first"))

	err := container.Save(t.Context(), "folder/blob", []byte("second"))

	if !errors.Is(err, blobstoring.ErrAlreadyExists) {
		t.Errorf("Save under a taken name: %v, want %v", err, blobstoring.ErrAlreadyExists)
	}
	wantContent(t, container, "folder/blob", []byte("first"))
}

func missingBlob(t *testing.T, container blobstoring.Container) {
	wantMissing(t, container, "blob")
	wantMissing(t, container, "folder/blob")
}

func deletes(t *testing.T, container blobstoring.Container) {
	save(t, container, "folder/blob", []byte("first"))
	save(t, container, "folder/other", []byte("other"))

	remove(t, container, "folder/blob")

	wantMissing(t, container, "folder/blob")
	wantContent(t, container, "folder/other", []byte("other"))

	save(t, container, "folder/blob", []byte("second"))
	wantContent(t, container, "folder/blob", []byte("second"))
}

func folder(t *testing.T, container blobstoring.Container) {
	save(t, container, "folder/blob", []byte("content"))

	wantMissing(t, container, "folder")
	wantMissing(t, container, "folder/blob/deeper")
	wantContent(t, container, "folder/blob", []byte("content"))

	remove(t, container, "folder/blob")
	wantMissing(t, container, "folder")
}

func refusesInvalidNames(t *testing.T, container blobstoring.Container) {
	for _, name := range []string{
		"", " ", ".", "..", "/", "/blob", "blob/", "folder//blob", "./blob", "../blob", "folder/../blob",
		"folder/..", "blob\x00", "blob\xff",
	} {
		for method, err := range callAll(t.Context(), container, name) {
			if err == nil {
				t.Errorf("%s of the name %q succeeded, want an error", method, name)
			}
			if errors.Is(err, blobstoring.ErrNotFound) {
				t.Errorf("%s of the name %q: %v, want an invalid name", method, name, err)
			}
		}
	}
}

func refusesEndedContext(t *testing.T, container blobstoring.Container) {
	save(t, container, "blob", []byte("content"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	for method, err := range callAll(ctx, container, "blob") {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v, want %v", method, err, context.Canceled)
		}
	}
	if err := container.Save(ctx, "new", []byte("content")); !errors.Is(err, context.Canceled) {
		t.Errorf("Save of a new blob: %v, want %v", err, context.Canceled)
	}

	wantContent(t, container, "blob", []byte("content"))
	wantExists(t, container, "new", false)
}

func savesConcurrently(t *testing.T, container blobstoring.Container) {
	name := func(i int) string { return fmt.Sprintf("folder/%d", i) }
	var group sync.WaitGroup
	for i := range 10 {
		group.Go(func() {
			if err := container.Save(t.Context(), name(i), []byte(name(i))); err != nil {
				t.Errorf("Save %q: %v", name(i), err)
			}
		})
	}
	group.Wait()

	for i := range 10 {
		wantContent(t, container, name(i), []byte(name(i)))
	}
}

// callAll calls every method and returns its error by its name.
func callAll(ctx context.Context, container blobstoring.Container, name string) map[string]error {
	_, getErr := container.Get(ctx, name)
	_, existsErr := container.Exists(ctx, name)
	return map[string]error{
		"Save":   container.Save(ctx, name, []byte("content")),
		"Get":    getErr,
		"Exists": existsErr,
		"Delete": container.Delete(ctx, name),
	}
}

func save(t *testing.T, container blobstoring.Container, name string, content []byte) {
	t.Helper()
	if err := container.Save(t.Context(), name, content); err != nil {
		t.Fatalf("Save %q: %v", name, err)
	}
}

func remove(t *testing.T, container blobstoring.Container, name string) {
	t.Helper()
	if err := container.Delete(t.Context(), name); err != nil {
		t.Fatalf("Delete %q: %v", name, err)
	}
}

func wantContent(t *testing.T, container blobstoring.Container, name string, want []byte) {
	t.Helper()
	got, err := container.Get(t.Context(), name)
	if err != nil {
		t.Fatalf("Get %q: %v", name, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("Get %q returned %d bytes, %.20q, want %d, %.20q", name, len(got), got, len(want), want)
	}
}

func wantExists(t *testing.T, container blobstoring.Container, name string, want bool) {
	t.Helper()
	got, err := container.Exists(t.Context(), name)
	if err != nil {
		t.Fatalf("Exists %q: %v", name, err)
	}
	if got != want {
		t.Errorf("Exists %q is %t, want %t", name, got, want)
	}
}

// wantMissing checks that no method finds the blob, and that deleting it is not
// an error.
func wantMissing(t *testing.T, container blobstoring.Container, name string) {
	t.Helper()
	wantExists(t, container, name, false)
	if _, err := container.Get(t.Context(), name); !errors.Is(err, blobstoring.ErrNotFound) {
		t.Errorf("Get %q: %v, want %v", name, err, blobstoring.ErrNotFound)
	}
	remove(t, container, name)
}
