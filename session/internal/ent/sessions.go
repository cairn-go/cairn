package ent

import (
	"context"
	"time"
	"uuid"

	entsql "entgo.io/ent/dialect/sql"

	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/session/internal/ent/gen"
	"github.com/cairn-go/cairn/session/internal/ent/gen/session"
)

// maxDeleted bounds how many expired sessions one sign-in deletes.
const maxDeleted = 100

// A Session is a signed-in browser. TokenHash is all that is known of the token
// in its cookie.
type Session struct {
	ID        uuid.UUID
	TokenHash []byte
	User      security.User
	IDToken   string
	ExpiresAt time.Time
}

// SessionRepository reads and writes the sessions.
type SessionRepository struct {
	client *gen.Client
}

// NewSessionRepository returns the repository on the client of the sessions.
func NewSessionRepository(client *gen.Client) *SessionRepository {
	return &SessionRepository{client: client}
}

// FindUser returns the user of the session with this token, and false when there
// is none or it has expired.
func (r *SessionRepository) FindUser(ctx context.Context, tokenHash []byte, now time.Time) (security.User, bool, error) {
	row, err := r.client.Session.Query().
		Where(session.TokenHash(tokenHash), session.ExpiresAtGT(now)).
		Only(ctx)
	if gen.IsNotFound(err) {
		return security.User{}, false, nil
	}
	if err != nil {
		return security.User{}, false, err
	}
	return security.User{ID: uuid.UUID(row.UserID), Name: row.UserName, Email: row.UserEmail}, true, nil
}

// Insert adds a session.
func (r *SessionRepository) Insert(ctx context.Context, s Session) error {
	return r.client.Session.Create().
		SetID(entcore.ID(s.ID)).
		SetTokenHash(s.TokenHash).
		SetUserID(entcore.ID(s.User.ID)).
		SetUserName(s.User.Name).
		SetUserEmail(s.User.Email).
		SetIDToken(s.IDToken).
		SetExpiresAt(s.ExpiresAt).
		Exec(ctx)
}

// UpdateUser gives the live sessions of a user their current name and email. It
// locks them in the order of their ids: two sign-ins of the user at the same time
// would otherwise wait for each other.
func (r *SessionRepository) UpdateUser(ctx context.Context, user security.User, now time.Time) error {
	if err := entcore.RequireUnitOfWork(ctx); err != nil {
		return err
	}
	ids, err := r.client.Session.Query().
		Where(
			session.UserID(entcore.ID(user.ID)),
			session.ExpiresAtGT(now),
			session.Or(session.UserNameNEQ(user.Name), session.UserEmailNEQ(user.Email)),
		).
		Order(session.ByID()).
		ForUpdate().
		IDs(ctx)
	if err != nil || len(ids) == 0 {
		return err
	}
	return r.client.Session.Update().
		Where(session.IDIn(ids...)).
		SetUserName(user.Name).
		SetUserEmail(user.Email).
		Exec(ctx)
}

// DeleteExpired deletes some of the expired sessions, without waiting for those
// that another transaction is deleting.
func (r *SessionRepository) DeleteExpired(ctx context.Context, now time.Time) error {
	if err := entcore.RequireUnitOfWork(ctx); err != nil {
		return err
	}
	ids, err := r.client.Session.Query().
		Where(session.ExpiresAtLTE(now)).
		Limit(maxDeleted).
		ForUpdate(entsql.WithLockAction(entsql.SkipLocked)).
		IDs(ctx)
	if err != nil || len(ids) == 0 {
		return err
	}
	_, err = r.client.Session.Delete().Where(session.IDIn(ids...)).Exec(ctx)
	return err
}

// Delete deletes the session with this token, if there is one, expired or not,
// and returns its id token.
func (r *SessionRepository) Delete(ctx context.Context, tokenHash []byte) (idToken string, err error) {
	if err := entcore.RequireUnitOfWork(ctx); err != nil {
		return "", err
	}
	row, err := r.client.Session.Query().Where(session.TokenHash(tokenHash)).ForUpdate().Only(ctx)
	if gen.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return row.IDToken, r.client.Session.DeleteOne(row).Exec(ctx)
}
