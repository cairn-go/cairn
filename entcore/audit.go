package entcore

import (
	"errors"
	"time"
	"uuid"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/mixin"

	"github.com/cairn-go/cairn/ddd"
)

// The columns of the mixins.
const (
	createdAt = "created_at"
	createdBy = "created_by"
	updatedAt = "updated_at"
	updatedBy = "updated_by"
	deletedAt = "deleted_at"
	deletedBy = "deleted_by"
)

// Audit is the mixin of an aggregate that embeds [ddd.Audit]: when and by whom it
// was created and last updated. It only adds the columns; [SetAudit] fills them.
type Audit struct{ mixin.Schema }

// Fields implements [ent.Mixin].
func (Audit) Fields() []ent.Field {
	return []ent.Field{
		field.Time(createdAt).Immutable(),
		field.UUID(createdBy, ID{}).Optional().Immutable(),
		field.Time(updatedAt).Optional(),
		field.UUID(updatedBy, ID{}).Optional(),
	}
}

// SoftDelete is the mixin of an aggregate whose deletion keeps the row, besides
// [Audit]. Nothing hides the deleted rows: each query says that it wants
// deleted_at to be NULL. [SetSoftDelete] fills the columns.
type SoftDelete struct{ mixin.Schema }

// Fields implements [ent.Mixin].
func (SoftDelete) Fields() []ent.Field {
	return []ent.Field{
		field.Time(deletedAt).Optional(),
		field.UUID(deletedBy, ID{}).Optional(),
	}
}

// SetAudit writes the creation, for a new row, and the last update of an
// aggregate to the columns of [Audit]. A repository calls it on each save, with
// the Mutation() of ent's builder:
//
//	create := r.client.Role.Create().SetID(entcore.ID(role.ID()))
//	if err := entcore.SetAudit(create.Mutation(), &role.Audit); err != nil {
//
// An aggregate that the service did not mark as created cannot be saved.
func SetAudit(mutation ent.Mutation, audit *ddd.Audit) error {
	if mutation.Op().Is(ent.OpCreate) {
		if err := setMoment(mutation, createdAt, audit.CreatedAt(), createdBy, audit.CreatedBy()); err != nil {
			return err
		}
	}
	return setMoment(mutation, updatedAt, audit.UpdatedAt(), updatedBy, audit.UpdatedBy())
}

// SetSoftDelete writes the deletion of an aggregate to the columns of
// [SoftDelete], as [SetAudit] does.
func SetSoftDelete(mutation ent.Mutation, audit *ddd.Audit) error {
	return setMoment(mutation, deletedAt, audit.DeletedAt(), deletedBy, audit.DeletedBy())
}

// setMoment writes a time and a user, where the zero time and the nil id of
// ddd.Audit are NULL.
func setMoment(mutation ent.Mutation, atField string, at time.Time, byField string, by uuid.UUID) error {
	return errors.Join(
		setOrClear(mutation, atField, at, at.IsZero()),
		setOrClear(mutation, byField, ID(by), by == uuid.Nil()),
	)
}

func setOrClear(mutation ent.Mutation, name string, value ent.Value, empty bool) error {
	switch {
	case !empty:
		return mutation.SetField(name, value)
	case mutation.Op().Is(ent.OpCreate):
		return nil // a new row has NULL already
	default:
		return mutation.ClearField(name)
	}
}
