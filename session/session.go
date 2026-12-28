// Package session keeps users signed in: sessions stored in PostgreSQL, and a
// cookie that only holds a random token. It is the counterpart of ASP.NET Core's
// cookie authentication, which ABP relies on.
//
// A [Store] is listed among the host's modules, for the migrations of its table,
// and gives the current user to [security.Middleware]:
//
//	sessions, err := session.New(session.Config{…})
//	app, err := module.Compose(sessions, identity, …)
//	handler := security.Middleware(sessions, web.WriteError)(mux)
//
// A browser adds the cookie by itself, also to what a page of another subdomain of the
// same site sends. Nothing here refuses such a request: the host must, by putting
// [http.CrossOriginProtection] around its whole handler. Cairn's README shows how.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"time"
	"uuid"

	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/session/internal/ent"
	"github.com/cairn-go/cairn/uow"
)

// cookieName has the prefix with which browsers refuse the cookie unless it is
// Secure and set by this very host, for all its paths: another subdomain cannot
// put its own session in the user's browser.
const cookieName = "__Host-session"

// Config holds what the sessions need and their options.
type Config struct {
	DB         *sql.DB
	UnitOfWork *uow.Runner
	Now        func() time.Time
	// Lifetime is how long a session lasts from the sign-in, used or not. It is
	// at least a second.
	Lifetime time.Duration
}

// A Store creates, finds and revokes the sessions.
type Store struct {
	repository *ent.SessionRepository
	uow        *uow.Runner
	now        func() time.Time
	lifetime   time.Duration
	migrations fs.FS
}

var (
	_ module.Module          = (*Store)(nil)
	_ security.Authenticator = (*Store)(nil)
)

// New returns the sessions kept in the database of config. It does no I/O.
func New(config Config) (*Store, error) {
	if config.DB == nil || config.UnitOfWork == nil || config.Now == nil || config.Lifetime < time.Second {
		return nil, errors.New("session: DB, UnitOfWork, Now and a Lifetime of at least a second are required")
	}
	migrations, err := ent.Migrations()
	if err != nil {
		return nil, fmt.Errorf("session: %w", err)
	}
	return &Store{
		repository: ent.NewSessionRepository(ent.NewClient(config.DB)),
		uow:        config.UnitOfWork,
		now:        config.Now,
		lifetime:   config.Lifetime,
		migrations: migrations,
	}, nil
}

// Descriptor declares the table of the sessions to the host.
func (s *Store) Descriptor() module.Descriptor {
	return module.Descriptor{Name: "session", Migrations: s.migrations}
}

// Create signs user in and returns the cookie to set in the answer to r, whose
// own session, if it has one, ends. It keeps idToken, the proof of the sign-in
// that the identity provider wants back at sign-out, for [Store.Revoke] to return.
//
// The other sessions of the user get this name and email too. Create also
// deletes expired sessions. When the context of r is in a unit of work, Create is
// part of it: set the cookie once that is committed.
func (s *Store) Create(r *http.Request, user security.User, idToken string) (*http.Cookie, error) {
	if user.ID == uuid.Nil() {
		return nil, errors.New("session: a user without an id cannot sign in")
	}
	token := rand.Text()
	now := s.now()
	err := s.uow.Do(r.Context(), func(ctx context.Context) error {
		if err := s.repository.UpdateUser(ctx, user, now); err != nil {
			return fmt.Errorf("session: update the user's other sessions: %w", err)
		}
		if previous, err := r.Cookie(cookieName); err == nil {
			if _, err := s.repository.Delete(ctx, hash(previous.Value)); err != nil {
				return fmt.Errorf("session: end the browser's previous session: %w", err)
			}
		}
		err := s.repository.Insert(ctx, ent.Session{
			ID: uuid.NewV7(), TokenHash: hash(token), User: user, IDToken: idToken, ExpiresAt: now.Add(s.lifetime),
		})
		if err != nil {
			return fmt.Errorf("session: create a session: %w", err)
		}
		// Last, so that it holds its locks while waiting for no other sign-in.
		if err := s.repository.DeleteExpired(ctx, now); err != nil {
			return fmt.Errorf("session: delete the expired sessions: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return newCookie(token, int(s.lifetime/time.Second)), nil
}

// Authenticate implements [security.Authenticator]: it returns the user of the
// request's session, nobody when it has none, or an expired or revoked one.
func (s *Store) Authenticate(r *http.Request) (security.User, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return security.User{}, nil //nolint:nilerr // the only error is that there is no such cookie
	}
	user, _, err := s.repository.FindUser(r.Context(), hash(cookie.Value), s.now())
	if err != nil {
		return security.User{}, fmt.Errorf("session: find the session of the request: %w", err)
	}
	return user, nil
}

// Revoke signs the user of r out of this session, and leaves their others. It
// returns the id token given to [Store.Create], empty when r has no session any
// more, and the cookie to set in the answer, which removes the browser's.
func (s *Store) Revoke(r *http.Request) (idToken string, cookie *http.Cookie, err error) {
	if sent, err := r.Cookie(cookieName); err == nil {
		err := s.uow.Do(r.Context(), func(ctx context.Context) (err error) {
			idToken, err = s.repository.Delete(ctx, hash(sent.Value))
			return err
		})
		if err != nil {
			return "", nil, fmt.Errorf("session: revoke the session of the request: %w", err)
		}
	}
	return idToken, newCookie("", -1), nil
}

// newCookie returns the cookie holding token. A negative maxAge removes it.
func newCookie(token string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

// hash is what the database holds of a token, so that whoever reads it cannot
// use the sessions. The token is random: it needs neither salt nor a slow hash.
func hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
