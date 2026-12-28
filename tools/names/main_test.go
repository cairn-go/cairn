package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheNamesOfAFileAreRefused(t *testing.T) {
	t.Parallel()
	dir := repository(t, map[string]string{"notes.md": "first\nmade for Umbrella\n"})
	list := listOf(t, "raccoon-city\n\n  umbrella \r\n")

	code, out := call(t, nil, "-refused", list, dir)
	if code != 1 || !strings.HasPrefix(out, "notes.md:2: ") || strings.Count(out, "\n") != 1 {
		t.Errorf("the check ended with %d and said %q, want one violation, at notes.md:2", code, out)
	}
}

func TestTheNamesOfTheEnvironmentAreRefused(t *testing.T) {
	t.Parallel()
	dir := repository(t, map[string]string{"notes.md": "in Raccoon-City"})

	code, out := call(t, map[string]string{"REFUSED_NAMES": "umbrella\nraccoon-city"}, dir)
	if code != 1 || !strings.HasPrefix(out, "notes.md:1: ") {
		t.Errorf("the check ended with %d and said %q, want a violation at notes.md:1", code, out)
	}
}

func TestARefusedNameIsNeverPrinted(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]map[string]string{
		"in a file":                 {"notes.md": "UMBRELLA and umbrella"},
		"in the name of a file":     {"docs/Umbrella/umbrella.md": "see umbrella"},
		"in the number of a ticket": {"notes.md": "story " + "218254"},
		"with another one":          {"umbrella-academy.md": "umbrella-academy"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			code, out := call(t, nil, "-refused", listOf(t, "umbrella\numbrella-academy\n218254\n"), repository(t, files))
			if code != 1 || out == "" {
				t.Errorf("the check ended with %d and said %q, want a violation", code, out)
			}
			for _, refused := range []string{"umbrella", "academy", "218254"} {
				if strings.Contains(strings.ToLower(out), refused) {
					t.Errorf("the check said %q, which holds a refused name", out)
				}
			}
		})
	}
}

func TestAnErrorDoesNotPrintARefusedName(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "umbrella")
	code, out := call(t, nil, "-refused", listOf(t, "umbrella"), missing)
	if code != 1 || out == "" || strings.Contains(out, "umbrella") {
		t.Errorf("the check ended with %d and said %q, want an error without the name", code, out)
	}
}

func TestAListThatCannotBeUsedFails(t *testing.T) {
	t.Parallel()
	dir := repository(t, map[string]string{"notes.md": "nothing"})
	for name, test := range map[string]struct {
		environment map[string]string
		args        []string
	}{
		"a missing file":       {nil, []string{"-refused", filepath.Join(t.TempDir(), "missing"), dir}},
		"a folder":             {nil, []string{"-refused", t.TempDir(), dir}},
		"no file":              {nil, []string{"-refused", "", dir}},
		"an empty file":        {nil, []string{"-refused", listOf(t, ""), dir}},
		"blank lines":          {nil, []string{"-refused", listOf(t, " \n\n"), dir}},
		"an empty environment": {map[string]string{"REFUSED_NAMES": ""}, []string{dir}},
		"one empty list of two": {
			map[string]string{"REFUSED_NAMES": ""}, []string{"-refused", listOf(t, "umbrella"), dir},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if code, out := call(t, test.environment, test.args...); code == 0 || out == "" {
				t.Errorf("the check ended with %d and said %q, want an error", code, out)
			}
		})
	}
}

func TestWithoutAListTheRestIsChecked(t *testing.T) {
	t.Parallel()
	code, out := call(t, nil, repository(t, map[string]string{"notes.md": "umbrella"}))
	if code != 0 || !strings.Contains(out, "no list") {
		t.Errorf("the check ended with %d and said %q, want it to pass and to say that it has no list", code, out)
	}
	// Written so for this file to pass the check itself.
	ticket := strings.ReplaceAll("see ticket N", "N", "12")
	code, out = call(t, nil, repository(t, map[string]string{"notes.md": ticket}))
	if code != 1 || !strings.Contains(out, "notes.md:1: ") {
		t.Errorf("the check ended with %d and said %q, want a violation at notes.md:1", code, out)
	}
}

// call runs the command, and returns its exit code and what it says.
func call(t *testing.T, environment map[string]string, args ...string) (code int, out string) {
	t.Helper()
	var said strings.Builder
	code = run(t.Context(), args, func(name string) (string, bool) {
		value, set := environment[name]
		return value, set
	}, &said)
	return code, said.String()
}

func listOf(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "list")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
