package ddd

import (
	"time"
	"uuid"
)

// Audit records when an aggregate was created, last updated and deleted, and by
// whom. An aggregate embeds it. A zero time means never; a nil id means nobody:
// the application itself did it, with no user signed in.
//
// Nothing fills it behind the scenes: the application service calls the Mark
// method that fits before it saves the aggregate.
type Audit struct {
	state AuditState
}

// AuditState is the content of an Audit, to rebuild it from storage.
type AuditState struct {
	CreatedAt time.Time
	CreatedBy uuid.UUID
	UpdatedAt time.Time
	UpdatedBy uuid.UUID
	DeletedAt time.Time
	DeletedBy uuid.UUID
}

// RestoreAudit rebuilds the audit of a stored aggregate.
func RestoreAudit(state AuditState) Audit {
	return Audit{state: state}
}

// CreatedAt is when the aggregate was created.
func (a *Audit) CreatedAt() time.Time { return a.state.CreatedAt }

// CreatedBy is the id of the user who created the aggregate.
func (a *Audit) CreatedBy() uuid.UUID { return a.state.CreatedBy }

// UpdatedAt is when the aggregate was last updated. Its creation is no update.
func (a *Audit) UpdatedAt() time.Time { return a.state.UpdatedAt }

// UpdatedBy is the id of the user who last updated the aggregate.
func (a *Audit) UpdatedBy() uuid.UUID { return a.state.UpdatedBy }

// DeletedAt is when the aggregate was deleted.
func (a *Audit) DeletedAt() time.Time { return a.state.DeletedAt }

// DeletedBy is the id of the user who deleted the aggregate.
func (a *Audit) DeletedBy() uuid.UUID { return a.state.DeletedBy }

// MarkCreated records the creation. A time or a creator already set stays.
func (a *Audit) MarkCreated(at time.Time, by uuid.UUID) {
	setOnce(&a.state.CreatedAt, &a.state.CreatedBy, at, by)
}

// MarkUpdated records an update in place of the previous one. With a nil id, the
// previous user is forgotten too.
func (a *Audit) MarkUpdated(at time.Time, by uuid.UUID) {
	a.state.UpdatedAt, a.state.UpdatedBy = at, by
}

// MarkDeleted records the deletion. A time or a user already set stays.
func (a *Audit) MarkDeleted(at time.Time, by uuid.UUID) {
	setOnce(&a.state.DeletedAt, &a.state.DeletedBy, at, by)
}

// setOnce fills the time and the user, each only if it is still empty.
func setOnce(when *time.Time, who *uuid.UUID, at time.Time, by uuid.UUID) {
	if when.IsZero() {
		*when = at
	}
	if *who == uuid.Nil() {
		*who = by
	}
}
