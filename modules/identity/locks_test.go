package identity_test

import (
	"errors"
	"testing"

	"github.com/cairn-go/cairn/modules/identity/internal/ent"
	"github.com/cairn-go/cairn/uow"
)

// Every service locks a user in a unit of work, so only the repository can show what
// happens without one: the lock would end at once.
func TestAUserIsLockedOnlyInAUnitOfWork(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	ada := h.signIn(t, "Ada")
	users := ent.NewUserRepository(ent.NewClient(h.db))
	if _, err := users.Lock(t.Context(), ada.ID); !errors.Is(err, uow.ErrNoUnitOfWork) {
		t.Errorf("Lock returned %v, want %v", err, uow.ErrNoUnitOfWork)
	}
	if _, _, err := users.LockSubject(t.Context(), "Ada"); !errors.Is(err, uow.ErrNoUnitOfWork) {
		t.Errorf("LockSubject returned %v, want %v", err, uow.ErrNoUnitOfWork)
	}
}
