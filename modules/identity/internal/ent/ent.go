// Package ent keeps the users and the roles in PostgreSQL. Its folders: schema,
// written by hand; gen and migrations, written by "make generate".
package ent

import (
	"database/sql"
	"embed"
	"io/fs"
	"uuid"

	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/modules/identity/internal/ent/gen"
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

func toEntIDs(ids []uuid.UUID) []entcore.ID {
	converted := make([]entcore.ID, 0, len(ids))
	for _, id := range ids {
		converted = append(converted, entcore.ID(id))
	}
	return converted
}

func toRoleAudit(row *gen.Role) ddd.Audit {
	return ddd.RestoreAudit(ddd.AuditState{
		CreatedAt: row.CreatedAt, CreatedBy: uuid.UUID(row.CreatedBy),
		UpdatedAt: row.UpdatedAt, UpdatedBy: uuid.UUID(row.UpdatedBy),
	})
}

func toUserAudit(row *gen.User) ddd.Audit {
	return ddd.RestoreAudit(ddd.AuditState{
		CreatedAt: row.CreatedAt, CreatedBy: uuid.UUID(row.CreatedBy),
		UpdatedAt: row.UpdatedAt, UpdatedBy: uuid.UUID(row.UpdatedBy),
	})
}
