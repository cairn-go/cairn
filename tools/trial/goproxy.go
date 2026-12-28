package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"
)

// writeProxy writes in dir what a Go proxy would serve of the module at the root of
// repository, at this version. It holds the files that Git has, or would add. It returns
// those that Go leaves out of the archive of a module, and why.
func writeProxy(ctx context.Context, repository, dir, path, version string) (left []string, err error) {
	files, err := listFiles(ctx, repository)
	if err != nil {
		return nil, err
	}
	checked, err := zip.CheckFiles(files)
	if err != nil {
		return nil, err
	}
	for _, file := range checked.Omitted {
		left = append(left, fmt.Sprintf("%s: %v", file.Path, file.Err))
	}

	escaped, err := module.EscapePath(path)
	if err != nil {
		return nil, err
	}
	versions := filepath.Join(dir, filepath.FromSlash(escaped), "@v")
	if err := os.MkdirAll(versions, 0o750); err != nil {
		return nil, err
	}
	requirements, err := os.ReadFile(filepath.Join(repository, "go.mod")) //nolint:gosec // the caller chooses the folder
	if err != nil {
		return nil, err
	}
	info, err := json.Marshal(map[string]any{"Version": version, "Time": time.Now().UTC()})
	if err != nil {
		return nil, err
	}
	for name, content := range map[string][]byte{"list": []byte(version + "\n"), version + ".info": info, version + ".mod": requirements} {
		if err := os.WriteFile(filepath.Join(versions, name), content, 0o600); err != nil {
			return nil, err
		}
	}
	archive, err := os.Create(filepath.Join(versions, version+".zip")) //nolint:gosec // the caller chooses the folder
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, archive.Close()) }()
	return left, zip.Create(archive, module.Version{Path: path, Version: version}, files)
}

// listFiles returns what the next commit of all the changes would hold.
func listFiles(ctx context.Context, repository string) ([]zip.File, error) {
	command := exec.CommandContext(ctx, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	command.Dir = repository
	out, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("list the files of Git: %w", err)
	}
	var files []zip.File
	for name := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		file := repositoryFile{root: repository, name: name}
		if _, err := file.Lstat(); errors.Is(err, fs.ErrNotExist) {
			continue // deleted, and not committed yet
		}
		files = append(files, file)
	}
	return files, nil
}

// repositoryFile is a file for the archive, by its path in the repository.
type repositoryFile struct{ root, name string }

func (f repositoryFile) full() string { return filepath.Join(f.root, filepath.FromSlash(f.name)) }

func (f repositoryFile) Path() string                 { return f.name }
func (f repositoryFile) Lstat() (fs.FileInfo, error)  { return os.Lstat(f.full()) }
func (f repositoryFile) Open() (io.ReadCloser, error) { return os.Open(f.full()) }
