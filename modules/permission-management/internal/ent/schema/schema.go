// Package schema is the ent schema of permission-management, from which "make
// generate" writes the package gen and the migrations.
package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/modules/permission-management/shared"
)

// prefix starts the name of every table and index of the module.
const prefix = "permission_management_"

// Grant is one permission granted to a role or a user. The rows of one holder are
// an aggregate.
type Grant struct{ ent.Schema }

// Annotations names the table.
func (Grant) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: prefix + "grants"}}
}

// Fields are the grant's columns. A grant is never updated.
func (Grant) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", entcore.ID{}).Immutable(),
		field.String("provider_name").MaxRuneLen(shared.MaxProviderNameLength).Immutable().Comment("R for a role, U for a user."),
		field.UUID("provider_key", entcore.ID{}).Immutable().Comment("The id of the role or of the user, in identity."),
		field.String("name").MaxRuneLen(shared.MaxPermissionNameLength).Immutable().Comment("The permission's."),
	}
}

// Indexes grant a permission once, and find the grants of a role or a user.
func (Grant) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("provider_name", "provider_key", "name").Unique().StorageKey(prefix + "grants_provider_name_provider_key_name"),
	}
}
