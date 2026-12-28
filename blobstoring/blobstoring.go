// Package blobstoring lets modules store files without knowing where. The host
// chooses the provider, cairn/blobstoring/filesystem or cairn/blobstoring/s3,
// and gives each module its own container.
package blobstoring

import (
	"context"
	"fmt"
	"io/fs"
	"strings"

	"github.com/cairn-go/cairn/apperror"
)

// Codes of this package's application errors.
const (
	CodeNotFound      = "BlobStoring:NotFound"
	CodeAlreadyExists = "BlobStoring:AlreadyExists"
)

var (
	// ErrNotFound is returned, wrapped, by [Container].Get for a missing blob.
	ErrNotFound = apperror.New(apperror.NotFound, CodeNotFound, "the file does not exist")
	// ErrAlreadyExists is returned, wrapped, by [Container].Save when the name is taken.
	ErrAlreadyExists = apperror.New(apperror.Conflict, CodeAlreadyExists, "a file with this name already exists")
)

// A Container holds the blobs of one use, such as the covers of books. It is
// safe for concurrent use. The name of a blob may have folders: "2026/logo.png".
//
// Blobs are outside of the unit of work: delete one only once it is committed.
type Container interface {
	// Save stores a new blob. It never replaces one, but may not notice another
	// Save of the same name at the same moment: give each content its own name.
	Save(ctx context.Context, name string, content []byte) error
	// Get returns the content of a blob.
	Get(ctx context.Context, name string) ([]byte, error)
	// Exists reports whether there is a blob of this name.
	Exists(ctx context.Context, name string) (bool, error)
	// Delete removes a blob. A missing one is not an error.
	Delete(ctx context.Context, name string) error
}

// ValidateName reports a name that no blob can have: it must be one or more
// segments separated by "/", none of them empty, "." or "..". Every provider
// calls it before anything else.
func ValidateName(name string) error {
	if name == "." || strings.TrimSpace(name) == "" || strings.ContainsRune(name, 0) || !fs.ValidPath(name) {
		return fmt.Errorf("%q is not a valid blob name", name)
	}
	return nil
}

// ValidateContainerName reports a name that no container can have: it must be
// that of a blob without folders. Every provider calls it when it makes a
// container.
func ValidateContainerName(name string) error {
	if ValidateName(name) != nil || strings.Contains(name, "/") {
		return fmt.Errorf("%q is not a valid blob container name", name)
	}
	return nil
}
