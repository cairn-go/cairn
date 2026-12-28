package filesystem_test

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cairn-go/cairn/blobstoring"
	"github.com/cairn-go/cairn/blobstoring/filesystem"
	"github.com/cairn-go/cairn/blobstoring/internal/containertest"
)

func TestContainer(t *testing.T) {
	config := filesystem.Config{BasePath: filepath.Join(t.TempDir(), "made", "when", "needed")}
	containertest.Run(t, func(t *testing.T, name string) blobstoring.Container {
		return newContainer(t, config, name)
	})
}

func TestSaveWritesAFileInTheFolderOfTheContainer(t *testing.T) {
	base := t.TempDir()
	container := newContainer(t, filesystem.Config{BasePath: base}, "logos")

	if err := container.Save(t.Context(), "2026/logo.png", []byte("content")); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(base, "logos", "2026", "logo.png")) //nolint:gosec // a path of this test
	if err != nil || string(got) != "content" {
		t.Errorf("the file holds %q (%v), want the content of the blob", got, err)
	}
}

func TestSaveLetsOneOfSeveralSimultaneousCallsTakeAName(t *testing.T) {
	container := newContainer(t, filesystem.Config{BasePath: t.TempDir()}, "logos")

	var saved atomic.Int32
	var group sync.WaitGroup
	for range 10 {
		group.Go(func() {
			err := container.Save(t.Context(), "folder/blob", []byte("content"))
			if err == nil {
				saved.Add(1)
			} else if !errors.Is(err, blobstoring.ErrAlreadyExists) {
				t.Errorf("Save: %v, want %v", err, blobstoring.ErrAlreadyExists)
			}
		})
	}
	group.Wait()

	if got := saved.Load(); got != 1 {
		t.Errorf("%d calls saved the blob, want 1", got)
	}
}

func TestContainerNeverFollowsALinkOutOfItsFolder(t *testing.T) {
	base, outside := t.TempDir(), t.TempDir()
	secret := filepath.Join(outside, "secret")
	if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	container := newContainer(t, filesystem.Config{BasePath: base}, "logos")
	if err := os.Symlink(outside, filepath.Join(base, "logos", "link")); err != nil {
		t.Fatal(err)
	}

	if content, err := container.Get(t.Context(), "link/secret"); err == nil {
		t.Errorf("Get returned %q, want an error", content)
	}
	if err := container.Save(t.Context(), "link/new", []byte("content")); err == nil {
		t.Error("Save succeeded, want an error")
	}
	if err := container.Delete(t.Context(), "link/secret"); err == nil {
		t.Error("Delete succeeded, want an error")
	}
	if _, err := os.Stat(secret); err != nil {
		t.Errorf("the file outside of the container: %v", err)
	}
}

func TestSaveRefusesTheNameOfAFolder(t *testing.T) {
	container := newContainer(t, filesystem.Config{BasePath: t.TempDir()}, "logos")
	if err := container.Save(t.Context(), "folder/blob", nil); err != nil {
		t.Fatalf("Save: %v", err)
	}

	for _, name := range []string{"folder", "folder/blob/deeper"} {
		if err := container.Save(t.Context(), name, nil); err == nil || errors.Is(err, blobstoring.ErrAlreadyExists) {
			t.Errorf("Save %q: %v, want an error that names no existing blob", name, err)
		}
	}
}

func TestNewContainerRefusesAWrongConfiguration(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct{ basePath, name string }{
		"no base path":               {basePath: "", name: "logos"},
		"a base path that is a file": {basePath: file, name: "logos"},
		"no name":                    {basePath: t.TempDir(), name: ""},
		"a name out of the folder":   {basePath: t.TempDir(), name: ".."},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := filesystem.NewContainer(filesystem.Config{BasePath: test.basePath}, test.name); err == nil {
				t.Error("NewContainer succeeded, want an error")
			}
		})
	}
}

func newContainer(t *testing.T, config filesystem.Config, name string) *filesystem.Container {
	t.Helper()
	container, err := filesystem.NewContainer(config, name)
	if err != nil {
		t.Fatalf("NewContainer: %v", err)
	}
	return container
}
