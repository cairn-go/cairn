package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The names that these tests refuse. They are made up.
var umbrella = refusing("umbrella", "raccoon-city")

func TestARefusedNameIsFoundWhereverItIs(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]map[string]string{
		"alone":                 {"notes.md": "first\nsecond\nUmbrella\n"},
		"in capitals":           {"notes.md": "\n\nUMBRELLA"},
		"inside a longer word":  {"notes.md": "\n\ntheUmbrellaHost"},
		"in an address":         {"notes.md": "\n\nhttps://app.umbrella.example/x"},
		"with a hyphen":         {"notes.md": "\n\nprojects/raccoon-city-7"},
		"next to the Go path":   {"notes.md": "\n\nexample.test/umbrella/kit/umbrella"},
		"in a longer Go path":   {"notes.md": "\n\nexample.test/umbrella/kit-two"},
		"in the Go path's case": {"notes.md": "\n\nexample.test/Umbrella/kit"},
		"in a web address":      {"notes.md": "\n\nhttps://example.test/umbrella/kit"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files["go.mod"] = "module example.test/umbrella/kit\n"
			wantViolations(t, files, "notes.md:3: ")
		})
	}
}

func TestANumberOfAPrivateTicketIsFound(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"see #N", "(#N)", "#N: done", "Ticket N", "tickets N and N", "story N", "Stories N, N"} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			// Written so for this file to pass the check itself.
			text = strings.ReplaceAll(text, "N", "12")
			wantViolations(t, map[string]string{"code.go": "package code\n// " + text + "\n"}, "code.go:2: ")
		})
	}
}

func TestTheNameOfAFileIsRead(t *testing.T) {
	t.Parallel()
	wantViolations(t, map[string]string{"docs/umbrella.md": "nothing"}, "docs/***.md: ")
	wantViolations(t, map[string]string{"Umbrella/notes.md": "nothing"}, "***/notes.md: ")
}

func TestWhereALinkLeadsIsRead(t *testing.T) {
	t.Parallel()
	dir := repository(t, map[string]string{"notes.md": "nothing"})
	if err := os.Symlink("../umbrella", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	want(t, dir, "link:1: ")
}

func TestWhatIsNotRefusedPasses(t *testing.T) {
	t.Parallel()
	wantViolations(t, map[string]string{
		// The path of the Go module that holds the files, which each import repeats.
		"go.mod":  "module example.test/umbrella/kit\n",
		"code.go": "package code\n\nimport _ \"example.test/umbrella/kit/uow\"\n",
		"notes.md": "An umbrell, or a history 12.\n" +
			"The path is example.test/umbrella/kit, or `example.test/umbrella/kit`.\n",
		"styles.css": "a { color: #1a2b3c; }\n",
	})
}

func TestABinaryFileHoldsNamesButNoNumbers(t *testing.T) {
	t.Parallel()
	// Bytes that mean something else may look like a number, written so for this file to
	// pass the check itself.
	wantViolations(t, map[string]string{"kit.tgz": "\x1f\x8b\x00 #" + "12 \n"})
	wantViolations(t, map[string]string{"icon.bin": "\x00\n umbrella #" + "12 \n"}, "icon.bin:2: it holds a refused name")
}

func TestOnlyWhatGitWouldPublishIsRead(t *testing.T) {
	t.Parallel()
	wantViolations(t, map[string]string{".gitignore": "/out/\n", "out/notes.md": "umbrella"})
}

func TestAFolderWithoutFilesIsAnError(t *testing.T) {
	t.Parallel()
	if _, err := Check(t.Context(), repository(t, nil), umbrella); err == nil {
		t.Error("a check that read nothing passed")
	}
}

// wantViolations checks a folder that holds these files. Each violation must start as
// said, in this order.
func wantViolations(t *testing.T, files map[string]string, starts ...string) {
	t.Helper()
	want(t, repository(t, files), starts...)
}

func want(t *testing.T, dir string, starts ...string) {
	t.Helper()
	violations, err := Check(t.Context(), dir, umbrella)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(violations, starts, func(violation Violation, start string) bool {
		return strings.HasPrefix(violation.String(), start)
	}) {
		t.Errorf("got the violations %q, want them to start with %q", violations, starts)
	}
}

func repository(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	initialize := exec.CommandContext(t.Context(), "git", "init", "--quiet")
	initialize.Dir = dir
	if out, err := initialize.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for path, content := range files {
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
