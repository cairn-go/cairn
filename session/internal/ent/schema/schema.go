// Package schema is the ent schema of the sessions, from which "make generate"
// writes the package gen and the migrations.
package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"

	"github.com/cairn-go/cairn/entcore"
)

// prefix starts the name of the table and of its indexes.
const prefix = "session_"

// Session is a signed-in browser.
type Session struct{ ent.Schema }

// Annotations names the table.
func (Session) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: prefix + "sessions"}}
}

// Fields are the session's columns.
func (Session) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", entcore.ID{}).Immutable(),
		field.Bytes("token_hash").Immutable().Sensitive(),
		field.UUID("user_id", entcore.ID{}).Immutable(),
		field.String("user_name"),
		field.String("user_email"),
		field.String("id_token").Immutable().Sensitive(),
		field.Time("expires_at").Immutable(),
	}
}

// Indexes serve finding a session by its token, a user's sessions and the
// expired ones.
func (Session) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("token_hash").Unique().StorageKey(prefix + "sessions_token_hash"),
		index.Fields("user_id").StorageKey(prefix + "sessions_user_id"),
		index.Fields("expires_at").StorageKey(prefix + "sessions_expires_at"),
	}
}
