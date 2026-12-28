// Package filesystem stores blobs as files.
package filesystem

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/cairn-go/cairn/blobstoring"
)

// Config says where the files are.
type Config struct {
	// BasePath is the folder that has a folder for each container.
	BasePath string
}

// Container is a [blobstoring.Container] whose blobs are the files of a folder.
type Container struct {
	folder string
}

// NewContainer returns the container of the given name, and makes its folder
// when it is missing.
func NewContainer(config Config, name string) (*Container, error) {
	if strings.TrimSpace(config.BasePath) == "" {
		return nil, errors.New("the file system blob container has no base path")
	}
	if err := blobstoring.ValidateContainerName(name); err != nil {
		return nil, err
	}
	folder := filepath.Join(config.BasePath, name)
	if err := os.MkdirAll(folder, 0o750); err != nil {
		return nil, fmt.Errorf("make the folder of the blob container %q: %w", name, err)
	}
	return &Container{folder: folder}, nil
}

// Save implements [blobstoring.Container]. Of several calls with the same name
// at the same time, one succeeds.
func (c *Container) Save(ctx context.Context, name string, content []byte) error {
	return c.inFolder(ctx, "save", name, func(root *os.Root) error {
		if err := root.MkdirAll(path.Dir(name), 0o750); err != nil {
			return err
		}
		err := writeNew(root, name, content)
		if errors.Is(err, fs.ErrExist) {
			if taken, statErr := isBlob(root, name); statErr == nil && taken {
				return blobstoring.ErrAlreadyExists
			}
		}
		return err
	})
}

// Get implements [blobstoring.Container].
func (c *Container) Get(ctx context.Context, name string) (content []byte, err error) {
	err = c.inFolder(ctx, "get", name, func(root *os.Root) error {
		found, err := isBlob(root, name)
		if err != nil {
			return err
		}
		if !found {
			return blobstoring.ErrNotFound
		}
		content, err = root.ReadFile(name)
		if isMissing(err) { // deleted since
			return blobstoring.ErrNotFound
		}
		return err
	})
	return content, err
}

// Exists implements [blobstoring.Container].
func (c *Container) Exists(ctx context.Context, name string) (exists bool, err error) {
	err = c.inFolder(ctx, "look for", name, func(root *os.Root) error {
		exists, err = isBlob(root, name)
		return err
	})
	return exists, err
}

// Delete implements [blobstoring.Container].
func (c *Container) Delete(ctx context.Context, name string) error {
	return c.inFolder(ctx, "delete", name, func(root *os.Root) error {
		// Remove would also delete an empty folder.
		found, err := isBlob(root, name)
		if err != nil || !found {
			return err
		}
		if err := root.Remove(name); !isMissing(err) {
			return err
		}
		return nil
	})
}

// inFolder calls do with the container's folder, which nothing leaves, not even
// through a symbolic link. Its error says what was done to which blob.
func (c *Container) inFolder(ctx context.Context, action, name string, do func(*os.Root) error) error {
	if err := blobstoring.ValidateName(name); err != nil {
		return err
	}
	err := ctx.Err()
	if err == nil {
		err = c.withRoot(do)
	}
	if err != nil {
		return fmt.Errorf("%s the blob %q: %w", action, name, err)
	}
	return nil
}

func (c *Container) withRoot(do func(*os.Root) error) error {
	root, err := os.OpenRoot(c.folder)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // nothing is written through it
	return do(root)
}

// writeNew writes a file that must not exist, and removes it when that fails.
func writeNew(root *os.Root, name string, content []byte) error {
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, root.Remove(name))
	}
	return nil
}

// isBlob reports whether name is a file, and not a folder.
func isBlob(root *os.Root, name string) (bool, error) {
	info, err := root.Stat(name)
	if isMissing(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.Mode().IsRegular(), nil
}

// isMissing reports whether err says that there is no such file, for example
// because one of its folders is a file.
func isMissing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
