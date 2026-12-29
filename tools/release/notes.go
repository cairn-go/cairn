package main

import (
	"fmt"
	"strings"
)

// notesOf returns what the changelog says of a version, under the heading "## 0.1.0". The
// notes of a pre-release are those of the version that it prepares.
func notesOf(changelog, version string) (string, error) {
	number, _, _ := strings.Cut(version, "-")
	var notes strings.Builder
	within := false
	for line := range strings.Lines(changelog) {
		if heading, ok := strings.CutPrefix(line, "## "); ok {
			within = strings.TrimSpace(heading) == number
			continue
		}
		if within {
			notes.WriteString(line)
		}
	}
	text := strings.TrimSpace(notes.String())
	if text == "" {
		return "", fmt.Errorf("CHANGELOG.md says nothing under %q: write what changes, and how to migrate for what breaks", "## "+number)
	}
	return text + "\n", nil
}
