// Package schema is the ent schema of identity, from which "make generate" writes
// the package gen and the migrations.
package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/modules/identity/shared"
)

// prefix starts the name of every table and index of the module.
const prefix = "identity_"

// Role is an aggregate.
type Role struct{ ent.Schema }

// Annotations names the table.
func (Role) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: prefix + "roles"}}
}

// Mixin adds the columns of ddd.Audit.
func (Role) Mixin() []ent.Mixin { return []ent.Mixin{entcore.Audit{}} }

// Fields are the role's own columns.
func (Role) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", entcore.ID{}).Immutable(),
		field.String("name").MaxRuneLen(shared.MaxRoleNameLength),
		field.String("normalized_name"),
		field.Bool("is_static").Immutable(),
	}
}

// Indexes make a name unique, whatever its case.
func (Role) Indexes() []ent.Index {
	return []ent.Index{index.Fields("normalized_name").Unique().StorageKey(prefix + "roles_normalized_name")}
}

// User is the root of an aggregate.
type User struct{ ent.Schema }

// Annotations names the table.
func (User) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: prefix + "users"}}
}

// Mixin adds the columns of ddd.Audit.
func (User) Mixin() []ent.Mixin { return []ent.Mixin{entcore.Audit{}} }

// Fields are the user's own columns.
func (User) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", entcore.ID{}).Immutable(),
		field.String("subject").MaxRuneLen(shared.MaxSubjectLength).Immutable(),
		field.String("name").MaxRuneLen(shared.MaxUserNameLength),
		field.String("email").MaxRuneLen(shared.MaxEmailLength).Comment("Empty when the account has none."),
	}
}

// Edges lead to the children, inside the aggregate only.
func (User) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("roles", UserRole.Type).Annotations(entsql.OnDelete(entsql.Cascade)),
	}
}

// Indexes give each account one user.
func (User) Indexes() []ent.Index {
	return []ent.Index{index.Fields("subject").Unique().StorageKey(prefix + "users_subject")}
}

// UserRole is a role that a user has, a child of User.
type UserRole struct{ ent.Schema }

// Annotations names the table.
func (UserRole) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: prefix + "user_roles"}}
}

// Fields are the two sides. The role is another aggregate: an id, without an edge.
func (UserRole) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", entcore.ID{}).Immutable(),
		field.UUID("user_id", entcore.ID{}).Immutable(),
		field.UUID("role_id", entcore.ID{}).Immutable(),
	}
}

// Edges lead back to the root.
func (UserRole) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).Ref("roles").Field("user_id").Unique().Required().Immutable(),
	}
}

// Indexes give a role once to a user, and find the users of a role.
func (UserRole) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "role_id").Unique().StorageKey(prefix + "user_roles_user_id_role_id"),
		index.Fields("role_id").StorageKey(prefix + "user_roles_role_id"),
	}
}
