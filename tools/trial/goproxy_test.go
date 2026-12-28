package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheArchiveOfTheGoModuleHoldsWhatGitWouldKeep(t *testing.T) {
	t.Parallel()
	repository := t.TempDir()
	for name, content := range map[string]string{
		".gitignore":            "ignored.go\n",
		"go.mod":                "module example.test/kit\n\ngo 1.27\n",
		"kit.go":                "package kit\n",
		"deleted.go":            "package kit\n",
		"testdata/sample/s.txt": "a sample",
		"nested/go.mod":         "module example.test/kit/nested\n",
		"nested/nested.go":      "package nested\n",
	} {
		put(t, repository, name, content)
	}
	git(t, repository, "init", "--quiet")
	git(t, repository, "add", ".")
	put(t, repository, "new.go", "package kit\n")
	put(t, repository, "ignored.go", "package kit\n")
	if err := os.Remove(filepath.Join(repository, "deleted.go")); err != nil {
		t.Fatal(err)
	}

	proxy := t.TempDir()
	left, err := writeProxy(t.Context(), repository, proxy, "example.test/kit", "v0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 2 || !strings.HasPrefix(left[0], "nested/") || !strings.HasPrefix(left[1], "nested/") {
		t.Errorf("the archive leaves out %q, want the nested module", left)
	}

	got := download(t, proxy, "example.test/kit@v0.1.0")
	if want := []string{".gitignore", "go.mod", "kit.go", "new.go", "testdata/sample/s.txt"}; !slices.Equal(got, want) {
		t.Errorf("the go command finds %q in the archive, want %q", got, want)
	}
}

// download returns the files that the go command gets of a module from a proxy.
func download(t *testing.T, proxy, module string) []string {
	t.Helper()
	command := exec.CommandContext(t.Context(), "go", "mod", "download", "-json", module) //nolint:gosec // the module is the one of the test
	command.Dir = t.TempDir()
	command.Env = isolated("GOPROXY=file://"+proxy, "GOMODCACHE="+t.TempDir(), "GONOSUMDB=example.test", "GONOPROXY=none", "GOFLAGS=-modcacherw")
	out, err := command.Output()
	if err != nil {
		t.Fatalf("go mod download: %v\n%s", err, out)
	}
	var found struct{ Dir string }
	if err := json.Unmarshal(out, &found); err != nil {
		t.Fatal(err)
	}
	var files []string
	err = fs.WalkDir(os.DirFS(found.Dir), ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			files = append(files, name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // the arguments are those of the test
	command.Dir = dir
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func put(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
