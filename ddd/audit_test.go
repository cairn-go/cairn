package ddd_test

import (
	"testing"
	"time"
	"uuid"

	"github.com/cairn-go/cairn/ddd"
)

var (
	jane = uuid.MustParse("0197a5f0-0000-7000-8000-000000000001")
	cass = uuid.MustParse("0197a5f0-0000-7000-8000-000000000002")
	// nobody stands for work done with no user signed in.
	nobody = uuid.Nil()

	monday  = time.Date(2026, time.December, 21, 9, 0, 0, 0, time.UTC)
	tuesday = time.Date(2026, time.December, 22, 9, 0, 0, 0, time.UTC)
	never   time.Time
)

// audited is what an aggregate's readers see of its audit.
type audited interface {
	CreatedAt() time.Time
	CreatedBy() uuid.UUID
	UpdatedAt() time.Time
	UpdatedBy() uuid.UUID
	DeletedAt() time.Time
	DeletedBy() uuid.UUID
}

func check(t *testing.T, got audited, want ddd.AuditState) {
	t.Helper()
	state := ddd.AuditState{
		CreatedAt: got.CreatedAt(), CreatedBy: got.CreatedBy(),
		UpdatedAt: got.UpdatedAt(), UpdatedBy: got.UpdatedBy(),
		DeletedAt: got.DeletedAt(), DeletedBy: got.DeletedBy(),
	}
	if state != want {
		t.Errorf("audit:\n got %+v\nwant %+v", state, want)
	}
}

func TestNewAggregateHasNoAudit(t *testing.T) {
	check(t, &book{}, ddd.AuditState{})
}

func TestRestoredAuditGivesBackWhatWasStored(t *testing.T) {
	stored := ddd.AuditState{
		CreatedAt: monday, CreatedBy: jane,
		UpdatedAt: tuesday, UpdatedBy: cass,
		DeletedAt: tuesday, DeletedBy: jane,
	}
	check(t, &book{Audit: ddd.RestoreAudit(stored)}, stored)
}

func TestMarkCreatedKeepsWhatIsAlreadySet(t *testing.T) {
	tests := map[string]struct {
		before ddd.AuditState
		by     uuid.UUID
		want   ddd.AuditState
	}{
		"by a user": {
			by:   jane,
			want: ddd.AuditState{CreatedAt: tuesday, CreatedBy: jane},
		},
		"by nobody": {
			by:   nobody,
			want: ddd.AuditState{CreatedAt: tuesday},
		},
		"time already set": {
			before: ddd.AuditState{CreatedAt: monday},
			by:     jane,
			want:   ddd.AuditState{CreatedAt: monday, CreatedBy: jane},
		},
		"creator already set": {
			before: ddd.AuditState{CreatedBy: cass},
			by:     jane,
			want:   ddd.AuditState{CreatedAt: tuesday, CreatedBy: cass},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			b := book{Audit: ddd.RestoreAudit(test.before)}
			b.MarkCreated(tuesday, test.by)
			check(t, &b, test.want)
		})
	}
}

func TestMarkUpdatedReplacesTheLastUpdate(t *testing.T) {
	created := ddd.AuditState{CreatedAt: monday, CreatedBy: jane}
	tests := map[string]struct {
		updatedAt time.Time
		updatedBy uuid.UUID
		by        uuid.UUID
	}{
		"first update":                   {updatedAt: never, updatedBy: nobody, by: cass},
		"later update":                   {updatedAt: monday, updatedBy: jane, by: cass},
		"update by nobody clears the id": {updatedAt: monday, updatedBy: jane, by: nobody},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			before := created
			before.UpdatedAt, before.UpdatedBy = test.updatedAt, test.updatedBy
			b := book{Audit: ddd.RestoreAudit(before)}

			b.MarkUpdated(tuesday, test.by)

			want := created
			want.UpdatedAt, want.UpdatedBy = tuesday, test.by
			check(t, &b, want)
		})
	}
}

func TestMarkDeletedKeepsTheFirstDeletionAndIsNoUpdate(t *testing.T) {
	created := ddd.AuditState{CreatedAt: monday, CreatedBy: jane}
	tests := map[string]struct {
		deletedAt time.Time
		deletedBy uuid.UUID
		by        uuid.UUID
		wantAt    time.Time
		wantBy    uuid.UUID
	}{
		"by a user":       {by: cass, wantAt: tuesday, wantBy: cass},
		"by nobody":       {by: nobody, wantAt: tuesday, wantBy: nobody},
		"already deleted": {deletedAt: monday, deletedBy: jane, by: cass, wantAt: monday, wantBy: jane},
		"already deleted by nobody": {
			deletedAt: monday, deletedBy: nobody, by: cass, wantAt: monday, wantBy: cass,
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			before := created
			before.DeletedAt, before.DeletedBy = test.deletedAt, test.deletedBy
			b := book{Audit: ddd.RestoreAudit(before)}

			b.MarkDeleted(tuesday, test.by)

			want := created
			want.DeletedAt, want.DeletedBy = test.wantAt, test.wantBy
			check(t, &b, want)
		})
	}
}
