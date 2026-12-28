package session_test

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/session"
	"github.com/cairn-go/cairn/uow"
	"github.com/cairn-go/cairn/web"
)

const lifetime = 2 * time.Hour

func TestARequestWithASessionHasItsUser(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	jane := newUser("Jane")
	cookie := app.signIn(t, jane, "")
	app.signIn(t, newUser("John"), "")

	if got := app.userOf(t, cookie); got != jane {
		t.Errorf("the current user is %+v, want %+v", got, jane)
	}
}

func TestAUserWithoutEmailCanHaveASession(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	jane := security.User{ID: uuid.NewV7(), Name: "Jane"}
	if got := app.userOf(t, app.signIn(t, jane, "")); got != jane {
		t.Errorf("the current user is %+v, want %+v", got, jane)
	}
}

func TestTheCookieIsKeptFromScriptsAndOtherSites(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	got := app.signIn(t, newUser("Jane"), "")
	want := &http.Cookie{
		Name: "__Host-session", Path: "/", MaxAge: int(lifetime.Seconds()),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}
	if diff := cmp.Diff(want, got, cmpopts.IgnoreFields(http.Cookie{}, "Value")); diff != "" {
		t.Errorf("the cookie (-want +got):\n%s", diff)
	}
	if err := got.Valid(); err != nil || got.Value == "" {
		t.Errorf("the cookie %v cannot be sent: %v", got, err)
	}
}

func TestAnExpiredSessionHasNoUser(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	jane := newUser("Jane")
	cookie := app.signIn(t, jane, "")

	app.now = app.now.Add(lifetime - time.Second)
	if got := app.userOf(t, cookie); got != jane {
		t.Errorf("just before the end, the current user is %+v, want %+v", got, jane)
	}
	app.now = app.now.Add(time.Second)
	if got := app.userOf(t, cookie); got != (security.User{}) {
		t.Errorf("at the end, the current user is still %+v", got)
	}
}

func TestARevokedSessionHasNoUser(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	jane := newUser("Jane")
	cookie, elsewhere := app.signIn(t, jane, "the id token"), app.signIn(t, jane, "another one")

	idToken, cleared, err := app.sessions.Revoke(request(t, cookie))
	if err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if idToken != "the id token" {
		t.Errorf("the id token is %q, want that of the session", idToken)
	}
	want := &http.Cookie{
		Name: cookie.Name, Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}
	if diff := cmp.Diff(want, cleared); diff != "" {
		t.Errorf("the cookie that removes the browser's (-want +got):\n%s", diff)
	}
	if got := app.userOf(t, cookie); got != (security.User{}) {
		t.Errorf("the current user is still %+v", got)
	}
	if got := app.userOf(t, elsewhere); got != jane {
		t.Errorf("the user's other session has %+v, want %+v", got, jane)
	}
}

func TestRevokingNoSessionStillRemovesTheCookie(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	revoked := app.signIn(t, newUser("Jane"), "the id token")
	if _, _, err := app.sessions.Revoke(request(t, revoked)); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	for name, cookie := range map[string]*http.Cookie{"no cookie": nil, "revoked": revoked} {
		idToken, cleared, err := app.sessions.Revoke(request(t, cookie))
		if err != nil || idToken != "" || cleared == nil || cleared.MaxAge >= 0 {
			t.Errorf("%s: Revoke returned %q, %v, %v", name, idToken, cleared, err)
		}
	}
}

func TestARequestWithoutASessionIsAnonymous(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	cookie := app.signIn(t, newUser("Jane"), "")
	for name, value := range map[string]string{"empty": "", "unknown": strings.Repeat("A", len(cookie.Value)), "longer": cookie.Value + "A"} {
		sent := &http.Cookie{Name: cookie.Name, Value: value, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
		if got := app.userOf(t, sent); got != (security.User{}) {
			t.Errorf("%s: the current user is %+v", name, got)
		}
	}
	if got := app.userOf(t, nil); got != (security.User{}) {
		t.Errorf("no cookie: the current user is %+v", got)
	}
}

func TestTheDatabaseDoesNotHoldTheCookiesToken(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	cookie := app.signIn(t, newUser("Jane"), "the id token")
	var row string
	if err := app.db.QueryRowContext(t.Context(), "SELECT s::text FROM session_sessions s").Scan(&row); err != nil {
		t.Fatalf("read the session: %v", err)
	}
	if strings.Contains(row, cookie.Value) || strings.Contains(row, hex.EncodeToString([]byte(cookie.Value))) {
		t.Errorf("the row holds the token: %s", row)
	}
}

func TestSigningInAgainEndsTheSessionOfTheBrowser(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	before, jane := app.signIn(t, newUser("John"), ""), newUser("Jane")
	after, err := app.sessions.Create(request(t, before), jane, "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got := app.userOf(t, before); got != (security.User{}) {
		t.Errorf("the session before still has %+v", got)
	}
	if got := app.userOf(t, after); got != jane {
		t.Errorf("the new session has %+v, want %+v", got, jane)
	}
}

func TestSigningInRefreshesTheUsersOtherSessions(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	before, john := newUser("Jane"), newUser("John")
	cookie, johns := app.signIn(t, before, ""), app.signIn(t, john, "")

	after := security.User{ID: before.ID, Name: "Jane Doe", Email: "jane.doe@example.com"}
	app.signIn(t, after, "")

	if got := app.userOf(t, cookie); got != after {
		t.Errorf("the first session has %+v, want %+v", got, after)
	}
	if got := app.userOf(t, johns); got != john {
		t.Errorf("another user's session has %+v, want %+v", got, john)
	}
}

func TestSigningInRemovesTheExpiredSessions(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	app.signIn(t, newUser("Jane"), "")
	app.signIn(t, newUser("John"), "")
	app.now = app.now.Add(lifetime)
	app.signIn(t, newUser("Jack"), "")
	if got := app.count(t); got != 1 {
		t.Errorf("%d sessions are kept, want the live one", got)
	}
}

// Each one deletes the expired sessions and renames the user in the others.
func TestAUserCanSignInFromSeveralBrowsersAtTheSameTime(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	jane := newUser("Jane")
	for range 10 {
		app.signIn(t, jane, "")
	}
	app.now = app.now.Add(lifetime)
	var browsers sync.WaitGroup
	for i := range 10 {
		browsers.Go(func() {
			user := security.User{ID: jane.ID, Name: fmt.Sprint("Jane ", i)}
			if _, err := app.sessions.Create(request(t, nil), user, ""); err != nil {
				t.Errorf("Create: %v", err)
			}
		})
	}
	browsers.Wait()
	if got := app.count(t); got != 10 {
		t.Errorf("%d sessions are kept, want the 10 live ones", got)
	}
}

func TestASessionBelongsToTheCallersUnitOfWork(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	errLater := errors.New("a later step failed")
	signIn := request(t, nil)
	err := app.uow.Do(t.Context(), func(ctx context.Context) error {
		if _, err := app.sessions.Create(signIn.WithContext(ctx), newUser("Jane"), ""); err != nil {
			t.Errorf("Create: %v", err)
		}
		return errLater
	})
	if !errors.Is(err, errLater) {
		t.Fatalf("Do returned %v", err)
	}
	if got := app.count(t); got != 0 {
		t.Errorf("%d sessions were kept", got)
	}
}

func TestAnAnonymousUserHasNoSession(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	if cookie, err := app.sessions.Create(request(t, nil), security.User{Name: "Nobody"}, ""); err == nil {
		t.Errorf("Create returned %v and no error", cookie)
	}
}

func TestARequestFailsWhenItsSessionCannotBeRead(t *testing.T) {
	t.Parallel()
	app := newApplication(t)
	cookie := app.signIn(t, newUser("Jane"), "")
	if _, err := app.db.ExecContext(t.Context(), "DROP TABLE session_sessions"); err != nil {
		t.Fatalf("break the store: %v", err)
	}
	recorder := httptest.NewRecorder()
	security.Middleware(app.sessions, web.WriteError)(http.NotFoundHandler()).ServeHTTP(recorder, request(t, cookie))
	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "session_sessions") {
		t.Errorf("answered %d %s, want 500 without the cause", recorder.Code, recorder.Body)
	}
}

func TestNewRefusesAnIncompleteConfiguration(t *testing.T) {
	t.Parallel()
	db := new(sql.DB)
	complete := session.Config{
		DB: db, UnitOfWork: uow.New(db, events.NewBus(), slog.New(slog.DiscardHandler)), Now: time.Now, Lifetime: time.Second,
	}
	if _, err := session.New(complete); err != nil {
		t.Errorf("a complete configuration is refused: %v", err)
	}
	for name, remove := range map[string]func(*session.Config){
		"DB":             func(c *session.Config) { c.DB = nil },
		"UnitOfWork":     func(c *session.Config) { c.UnitOfWork = nil },
		"Now":            func(c *session.Config) { c.Now = nil },
		"Lifetime":       func(c *session.Config) { c.Lifetime = 0 },
		"short Lifetime": func(c *session.Config) { c.Lifetime = time.Millisecond },
	} {
		config := complete
		remove(&config)
		if _, err := session.New(config); err == nil {
			t.Errorf("without %s, New returned no error", name)
		}
	}
}

// application is a host with sessions alone.
type application struct {
	db       *sql.DB
	uow      *uow.Runner
	sessions *session.Store
	now      time.Time
}

func newApplication(t *testing.T) *application {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	db := newDatabase(t)
	app := &application{
		db: db, uow: uow.New(db, events.NewBus(), logger), now: time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC),
	}
	sessions, err := session.New(session.Config{
		DB: db, UnitOfWork: app.uow, Now: func() time.Time { return app.now }, Lifetime: lifetime,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	app.sessions = sessions
	modules, err := module.Compose(sessions)
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	if err := entcore.Migrate(t.Context(), db, modules, logger); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return app
}

// signIn returns the cookie of a new session, in a browser that has none.
func (a *application) signIn(t *testing.T, user security.User, idToken string) *http.Cookie {
	t.Helper()
	cookie, err := a.sessions.Create(request(t, nil), user, idToken)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return cookie
}

// userOf returns the current user of a request with this cookie, the zero User
// when it is anonymous.
func (a *application) userOf(t *testing.T, cookie *http.Cookie) security.User {
	t.Helper()
	var user security.User
	handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { user, _ = security.CurrentUser(r.Context()) })
	recorder := httptest.NewRecorder()
	security.Middleware(a.sessions, web.WriteError)(handler).ServeHTTP(recorder, request(t, cookie))
	if recorder.Code != http.StatusOK {
		t.Errorf("answered %d %s", recorder.Code, recorder.Body)
	}
	return user
}

func (a *application) count(t *testing.T) (sessions int) {
	t.Helper()
	if err := a.db.QueryRowContext(t.Context(), "SELECT count(*) FROM session_sessions").Scan(&sessions); err != nil {
		t.Fatalf("count the sessions: %v", err)
	}
	return sessions
}

func request(t *testing.T, cookie *http.Cookie) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	return r
}

func newUser(name string) security.User {
	return security.User{ID: uuid.NewV7(), Name: name, Email: strings.ToLower(name) + "@example.com"}
}
