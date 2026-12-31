package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"
)

// The number of a ticket, unless it is part of a word or of a colour, or that of a user
// story.
var number = regexp.MustCompile(`(?i)(?:^|[^\w&])#[0-9]{1,5}\b|\b(?:tickets?|story|stories) #?[0-9]+`)

// A Violation is a place that holds what must not be published. It does not say what,
// for the output of the command to be public.
type Violation struct {
	// File is the path of the file, without the refused names that it holds.
	File string
	// Line is 0 when the path itself is refused.
	Line int
	// Reason says what is wrong.
	Reason string
}

func (v Violation) String() string {
	if v.Line == 0 {
		return fmt.Sprintf("%s: %s", v.File, v.Reason)
	}
	return fmt.Sprintf("%s:%d: %s", v.File, v.Line, v.Reason)
}

// Check returns the violations in the files of this folder that Git holds or would add,
// at most one of each kind for a line.
func Check(ctx context.Context, dir string, names refusedNames) ([]Violation, error) {
	own, err := modulePath(ctx, dir)
	if err != nil {
		return nil, err
	}
	out, err := output(ctx, dir, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, fmt.Errorf("git finds no file in %s", dir)
	}
	files, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = files.Close() }() // only read from
	var violations []Violation
	for path := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
		content, err := read(files, path)
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted, and not committed yet
		}
		if err != nil {
			return nil, err
		}
		file := names.hide(path)
		if names.in([]byte(path)) {
			violations = append(violations, Violation{File: file, Reason: "the path of the file holds a refused name"})
		}
		hasNumbers := !isBinary(content)
		line := 0
		for text := range bytes.Lines(content) {
			line++
			if names.in(without(text, own)) {
				violations = append(violations, Violation{File: file, Line: line, Reason: "it holds a refused name"})
			}
			if hasNumbers && number.Match(text) {
				violations = append(violations, Violation{File: file, Line: line, Reason: "it holds the number of a private ticket or story: give the reason instead"})
			}
		}
	}
	return violations, nil
}

// isBinary tells the files that hold no text, as Git does. Their bytes may look like the
// number of a ticket by chance, which the longer refused names do not.
func isBinary(content []byte) bool {
	return bytes.IndexByte(content[:min(len(content), 8000)], 0) >= 0
}

// read returns the content of a file or, for a link, where it leads.
func read(files *os.Root, path string) ([]byte, error) {
	info, err := files.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := files.Readlink(path)
		return []byte(target), err
	}
	return files.ReadFile(path)
}

// without takes this path out of a text, where it is written as a Go import: neither a
// part of a longer path, nor of a web address.
func without(text []byte, path string) []byte {
	if path == "" {
		return text
	}
	var kept []byte
	for {
		start := bytes.Index(text, []byte(path))
		if start < 0 {
			return append(kept, text...)
		}
		end := start + len(path)
		before := start == 0 || !partOfPath(text[start-1]) && text[start-1] != '/'
		after := end == len(text) || !partOfPath(text[end])
		kept = append(kept, text[:start]...)
		if !before || !after {
			kept = append(kept, text[start:end]...)
		}
		kept = append(kept, ' ')
		text = text[end:]
	}
}

func partOfPath(char byte) bool {
	return char == '-' || char == '.' || char == '_' ||
		'0' <= char && char <= '9' || 'a' <= char && char <= 'z' || 'A' <= char && char <= 'Z'
}

// modulePath returns the path of the Go module that holds this folder, which its files
// have to write whatever it is, or "" without one.
func modulePath(ctx context.Context, dir string) (string, error) {
	out, err := output(ctx, dir, "go", "env", "GOMOD")
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(out)
	if path == "" || path == os.DevNull {
		return "", nil
	}
	content, err := os.ReadFile(path) //nolint:gosec // the go command names it
	if err != nil {
		return "", err
	}
	return modfile.ModulePath(content), nil
}

func output(ctx context.Context, dir, command string, args ...string) (string, error) {
	run := exec.CommandContext(ctx, command, args...) //nolint:gosec // the commands are those of this file
	run.Dir = dir
	var stderr bytes.Buffer
	run.Stderr = &stderr
	out, err := run.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", command, err, stderr.Bytes())
	}
	return string(out), nil
}
