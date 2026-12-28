package httpapi

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/modules/account/contracts"
	"github.com/cairn-go/cairn/modules/account/shared"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/session"
)

// errorPage is the page of the module's React package that explains a failure.
const errorPage = "/account/error"

// A Browser answers the visits by which users sign in and out. Each answer sends the
// browser elsewhere, failures included: nobody can read a problem document.
type Browser struct {
	accounts contracts.AccountAppService
	sessions *session.Store
	provider *provider
	logger   *slog.Logger
}

// NewBrowser returns the handlers. It does no I/O.
func NewBrowser(accounts contracts.AccountAppService, sessions *session.Store, config ProviderConfig, logger *slog.Logger) *Browser {
	return &Browser{accounts: accounts, sessions: sessions, provider: newProvider(config), logger: logger}
}

// Register serves the addresses on mux.
func (b *Browser) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/login", b.login)
	mux.HandleFunc("GET /auth/callback", b.callback)
	// Not a GET, which any other site could have the browser send.
	mux.HandleFunc("POST /auth/logout", b.logout)
}

// login sends the browser to the login page of the identity provider.
func (b *Browser) login(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	state := rand.Text()
	waiting := attempt{
		Nonce: rand.Text(),
		// PKCE wants at least 43 characters.
		Verifier:  rand.Text() + rand.Text(),
		ReturnURL: localPath(query.Get("returnUrl")),
	}
	address, err := b.provider.loginPage(r.Context(), state, waiting, query.Get("selectAccount") == "true")
	if err == nil {
		err = keepAttempt(w, r, state, waiting)
	}
	if err != nil {
		b.explain(w, r, shared.CodeSignInFailed, err)
		return
	}
	sendTo(w, r, address)
}

// callback receives the browser back from the login page.
func (b *Browser) callback(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	waiting, ok := takeAttempt(w, r, query.Get("state"))
	if !ok {
		b.explain(w, r, shared.CodeSignInExpired, errors.New("this browser waits for no such sign-in"))
		return
	}
	cookie, err := b.signIn(r, query, waiting)
	if err != nil {
		b.explain(w, r, shared.CodeSignInFailed, err)
		return
	}
	http.SetCookie(w, cookie)
	sendTo(w, r, waiting.ReturnURL)
}

// signIn returns the cookie of a new session, once everything is saved.
func (b *Browser) signIn(r *http.Request, query url.Values, waiting attempt) (*http.Cookie, error) {
	switch refusal := query.Get("error"); refusal {
	case "":
	case "access_denied":
		return nil, apperror.New(apperror.Forbidden, shared.CodeSignInFailed, "the user did not sign in at the identity provider")
	default:
		return nil, fmt.Errorf("the identity provider answered %q: %q", refusal, query.Get("error_description"))
	}
	info, idToken, err := b.provider.signedIn(r.Context(), query.Get("code"), waiting)
	if err != nil {
		return nil, err
	}
	user, err := b.accounts.SignIn(r.Context(), contracts.SignInDto{
		Subject: info.Subject, Name: info.Name, UserName: info.PreferredUsername,
		Email: info.Email, EmailVerified: bool(info.EmailVerified),
	})
	if err != nil {
		return nil, err
	}
	return b.sessions.Create(r, security.User{ID: user.ID, Name: user.Name, Email: user.Email}, idToken)
}

// logout ends the session, then sends the browser to end that of the identity
// provider: otherwise the next sign-in would ask for nothing.
func (b *Browser) logout(w http.ResponseWriter, r *http.Request) {
	idToken, cookie, err := b.sessions.Revoke(r)
	if err != nil {
		b.explain(w, r, shared.CodeSignOutFailed, err)
		return
	}
	http.SetCookie(w, cookie)
	address, err := b.provider.endOfSession(r.Context(), idToken)
	if err != nil {
		b.explain(w, r, shared.CodeSignOutIncomplete, err)
		return
	}
	sendTo(w, r, address)
}

// explain logs a failure and sends the browser to the page that explains it, with the
// module's own code when err has one.
func (b *Browser) explain(w http.ResponseWriter, r *http.Request, code string, err error) {
	level := slog.LevelError
	if known, ok := errors.AsType[*apperror.Error](err); ok && strings.HasPrefix(known.Code(), "Account:") {
		code = known.Code()
		level = slog.LevelInfo
	}
	if code == shared.CodeSignInExpired {
		level = slog.LevelInfo
	}
	b.logger.LogAttrs(r.Context(), level, "signing in or out failed", slog.String("route", r.Pattern), slog.String("code", code), slog.Any("error", err))
	sendTo(w, r, errorPage+"?"+url.Values{"code": {code}}.Encode())
}

func sendTo(w http.ResponseWriter, r *http.Request, address string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, address, http.StatusSeeOther)
}
