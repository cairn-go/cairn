// Package ent keeps the books in PostgreSQL. Its folders: schema, written by hand;
// gen and migrations, written by "make generate".
package ent

import (
	"database/sql"
	"embed"
	"io/fs"

	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/entcore/testdata/modules/books/internal/ent/gen"
)

//go:embed migrations
var files embed.FS

// Migrations are the module's SQL migrations.
func Migrations() (fs.FS, error) { return fs.Sub(files, "migrations") }

// NewClient returns the module's ent client, for its repositories. It works in
// the unit of work of the context of each call.
func NewClient(db *sql.DB) *gen.Client {
	return gen.NewClient(gen.Driver(entcore.NewDriver(db)))
}
