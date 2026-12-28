package account_test

import (
	"bytes"
	"context"
	"crypto/rsa"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/ddd"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/modules/account"
	"github.com/cairn-go/cairn/modules/account/contracts"
	"github.com/cairn-go/cairn/modules/account/shared"
	"github.com/cairn-go/cairn/modules/identity"
	identitycontracts "github.com/cairn-go/cairn/modules/identity/contracts"
	permissionmanagement "github.com/cairn-go/cairn/modules/permission-management"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/session"
	"github.com/cairn-go/cairn/testkit"
	"github.com/cairn-go/cairn/uow"
)

const (
	publicURL       = "https://app.example.com"
	firstAdminEmail = "ada@example.com"
	currentUserPath = "/api/account/current-user"
)

var ada = claims{
	"sub": "ada", "name": "Ada Lovelace", "preferred_username": "ada", "email": "ada@example.com", "email_verified": true,
}

var postgres testkit.Postgres

func TestMain(m *testing.M) { os.Exit(postgres.Run(m)) }

// A host serves identity, permission-management, which answers every permission
// check, and account, whose identity provider is a fake one.
type host struct {
	*testkit.Host
	db       *sql.DB
	provider *provider
	identity *identity.Module
	sessions *session.Store
	users    *usersOfIdentity
	// logs is what account has logged.
	logs bytes.Buffer
}

func newHost(t *testing.T) *host {
	t.Helper()
	h := &host{provider: newProvider(t)}
	var permissions *permissionmanagement.Module
	h.Host = testkit.NewHost(t, &postgres, func(services testkit.Services) (_ []module.Module, err error) {
		h.db = services.DB
		h.sessions, err = session.New(session.Config{
			DB: services.DB, UnitOfWork: services.UnitOfWork, Now: time.Now, Lifetime: time.Hour,
		})
		if err != nil {
			return nil, err
		}
		h.identity, err = identity.New(identity.Config{
			DB: services.DB, UnitOfWork: services.UnitOfWork, Checker: services.Checker, Now: time.Now,
		})
		if err != nil {
			return nil, err
		}
		permissions, err = permissionmanagement.New(permissionmanagement.Config{
			DB: services.DB, UnitOfWork: services.UnitOfWork, Permissions: services.Permissions,
			Users: h.identity.UserIntegration(), Roles: h.identity.RoleIntegration(),
		})
		if err != nil {
			return nil, err
		}
		h.users = &usersOfIdentity{UserIntegrationService: h.identity.UserIntegration()}
		accounts, err := account.New(account.Config{
			UnitOfWork: services.UnitOfWork, Users: h.users, Permissions: permissions.Integration(), Sessions: h.sessions,
			Logger: slog.New(slog.NewTextHandler(io.MultiWriter(t.Output(), &h.logs), nil)),
			SignIn: account.SignInConfig{
				PublicURL: publicURL, Issuer: h.provider.URL, ClientID: clientID, ClientSecret: clientSecret, FirstAdminEmail: firstAdminEmail,
			},
		})
		return []module.Module{h.sessions, h.identity, permissions, accounts}, err
	})
	h.Checker.Use(permissions.Checker())
	return h
}

// list returns every user, sorted by name.
func (h *host) list(t *testing.T) []identitycontracts.UserDto {
	t.Helper()
	page, err := h.identity.UserIntegration().GetList(t.Context(), identitycontracts.GetUserListInput{
		PagedAndSortedResultRequestDto: ddd.PagedAndSortedResultRequestDto{MaxResultCount: 100},
	})
	if err != nil {
		t.Fatalf("GetList: %v", err)
	}
	return page.Items
}

// A browser visits the host at its public address, and keeps its cookies.
type browser struct {
	host *host
	jar  *cookiejar.Jar
}

func (h *host) newBrowser(t *testing.T) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("make a cookie jar: %v", err)
	}
	return &browser{host: h, jar: jar}
}

func (b *browser) request(t *testing.T, method, address string) *http.Request {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, publicURL+address, http.NoBody)
	for _, cookie := range b.jar.Cookies(request.URL) {
		request.AddCookie(cookie)
	}
	return request
}

// visit returns the answer without following it.
func (b *browser) visit(t *testing.T, method, address string) *testkit.Response {
	t.Helper()
	request := b.request(t, method, address)
	response := b.host.Send(request)
	b.jar.SetCookies(request.URL, (&http.Response{Header: response.Header}).Cookies())
	return response
}

// follow visits an address and returns where it sends the browser.
func (b *browser) follow(t *testing.T, method, address string) string {
	t.Helper()
	response := b.visit(t, method, address)
	response.Want(t, http.StatusSeeOther, nil)
	return response.Header.Get("Location")
}

// signIn signs an account in, and returns where the browser arrives.
func (b *browser) signIn(t *testing.T, user claims) string {
	t.Helper()
	loginPage := b.follow(t, http.MethodGet, "/auth/login")
	return b.follow(t, http.MethodGet, "/auth/callback?"+b.host.provider.accept(t, loginPage, user).Encode())
}

// user returns who is signed in, the zero User for nobody.
func (b *browser) user(t *testing.T) security.User {
	t.Helper()
	user, err := b.host.sessions.Authenticate(b.request(t, http.MethodGet, "/"))
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	return user
}

func (b *browser) wantNobody(t *testing.T) {
	t.Helper()
	if user := b.user(t); user != (security.User{}) {
		t.Errorf("%+v is signed in, want nobody", user)
	}
}

// errorPage is where a failure sends the browser.
func errorPage(code string) string { return "/account/error?" + url.Values{"code": {code}}.Encode() }

func TestAUserSignsInAndGoesBackToTheirPage(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b := h.newBrowser(t)

	login := b.visit(t, http.MethodGet, "/auth/login?returnUrl=%2Fbooks%3Fsort%3Dtitle%23last")
	login.Want(t, http.StatusSeeOther, nil)
	loginPage := login.Header.Get("Location")
	parsed, err := url.Parse(loginPage)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := parsed.Query().Get("redirect_uri"), publicURL+"/auth/callback"; got != want {
		t.Errorf("the provider would send the browser back to %q, want %q", got, want)
	}
	if scopes := strings.Fields(parsed.Query().Get("scope")); !cmp.Equal(scopes, []string{"openid", "profile", "email"}) {
		t.Errorf("the scopes are %q", scopes)
	}
	callback := b.visit(t, http.MethodGet, "/auth/callback?"+h.provider.accept(t, loginPage, ada).Encode())
	callback.Want(t, http.StatusSeeOther, nil)

	if got, want := callback.Header.Get("Location"), "/books?sort=title#last"; got != want {
		t.Errorf("the browser goes to %q, want %q", got, want)
	}
	users := h.list(t)
	if len(users) != 1 {
		t.Fatalf("the users are %+v, want one", users)
	}
	if got, want := b.user(t), (security.User{ID: users[0].ID, Name: "Ada Lovelace", Email: "ada@example.com"}); got != want {
		t.Errorf("the user of the session is %+v, want %+v", got, want)
	}
	if cookies := b.jar.Cookies(b.request(t, http.MethodGet, "/").URL); len(cookies) != 1 {
		t.Errorf("the browser keeps the cookies %v, want only the session", cookies)
	}
	for _, response := range []*testkit.Response{login, callback} {
		if response.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("a cache may keep the answer %v", response.Header)
		}
		for _, cookie := range (&http.Response{Header: response.Header}).Cookies() {
			if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" {
				t.Errorf("the cookie %v is open to scripts or to other sites", cookie)
			}
		}
		for _, token := range h.provider.tokens() {
			for _, values := range response.Header {
				if strings.Contains(strings.Join(values, " "), token) || strings.Contains(string(response.Body), token) {
					t.Error("the browser got a token of the provider")
				}
			}
		}
	}
}

func TestSigningInOnlyLeadsToThisSite(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	for _, test := range []struct{ returnURL, want string }{
		{"/", "/"},
		{"/identity/users", "/identity/users"},
		{"/books?next=https://other.example", "/books?next=https://other.example"},
		{"", "/"},
		{"books", "/"},
		{"https://other.example", "/"},
		{"https:other.example", "/"},
		{"javascript:alert(1)", "/"},
		{"//other.example", "/"},
		{"///other.example", "/"},
		{`/\other.example`, "/"},
		{`\\other.example`, "/"},
		{`/books\..\..\other.example`, "/"},
		// Browsers leave these characters out, then read what remains.
		{"/\t/other.example", "/"},
		{"/\n/other.example", "/"},
		{" //other.example", "/"},
		{"\x00//other.example", "/"},
		// Once decoded, a path stays one: nobody decodes it again.
		{"/%2Fother.example", "/%2Fother.example"},
		{"/%5Cother.example", "/%5Cother.example"},
		{"%2F%2Fother.example", "/"},
		{"/" + strings.Repeat("a", 2000), "/"},
	} {
		b := h.newBrowser(t)
		loginPage := b.follow(t, http.MethodGet, "/auth/login?"+url.Values{"returnUrl": {test.returnURL}}.Encode())
		if got := b.follow(t, http.MethodGet, "/auth/callback?"+h.provider.accept(t, loginPage, ada).Encode()); got != test.want {
			t.Errorf("with the return address %q, the browser goes to %q, want %q", test.returnURL, got, test.want)
		}
	}
}

func TestTheUserFollowsTheirAccountAtEachSignIn(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b := h.newBrowser(t)
	b.signIn(t, ada)
	first := b.user(t)

	b.signIn(t, ada.with(claims{"name": "Ada King", "email": "ada.king@example.com"}))

	want := security.User{ID: first.ID, Name: "Ada King", Email: "ada.king@example.com"}
	if got := b.user(t); got != want {
		t.Errorf("the user of the session is %+v, want %+v", got, want)
	}
	if users := h.list(t); len(users) != 1 || users[0].Name != want.Name || users[0].Email != want.Email {
		t.Errorf("the users are %+v, want one, renamed", users)
	}
}

func TestSigningInAsSomeoneElseChangesTheUser(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b := h.newBrowser(t)
	b.signIn(t, ada)
	b.signIn(t, claims{"sub": "bob", "name": "Bob"})
	if got := b.user(t).Name; got != "Bob" {
		t.Errorf("%q is signed in, want Bob", got)
	}
	if users := h.list(t); len(users) != 2 {
		t.Errorf("the users are %+v, want two", users)
	}
}

func TestEveryUserHasAName(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	for name, test := range map[string]struct {
		account claims
		want    string
	}{
		"no name":               {ada.with(claims{"name": nil}), "ada"},
		"a blank name":          {ada.with(claims{"name": "  "}), "ada"},
		"no user name either":   {ada.with(claims{"name": nil, "preferred_username": nil}), "ada@example.com"},
		"nothing":               {claims{"sub": "2837465"}, "2837465"},
		"a name too long":       {ada.with(claims{"name": strings.Repeat("é", 300)}), strings.Repeat("é", 256)},
		"a name just as long":   {ada.with(claims{"name": strings.Repeat("é", 256)}), strings.Repeat("é", 256)},
		"cut between two words": {ada.with(claims{"name": strings.Repeat("a", 255) + " b"}), strings.Repeat("a", 255)},
	} {
		b := h.newBrowser(t)
		if got := b.signIn(t, test.account); got != "/" {
			t.Errorf("%s: the browser goes to %q", name, got)
		}
		if got := b.user(t).Name; got != test.want {
			t.Errorf("%s: the user is named %q, want %q", name, got, test.want)
		}
	}
}

func TestTheFirstAdministratorGetsTheRoleAtTheirFirstSignIn(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		account claims
		want    bool
	}{
		"the configured email": {ada, true},
		"in another case":      {ada.with(claims{"email": "Ada@Example.COM"}), true},
		"another email":        {ada.with(claims{"email": "bob@example.com"}), false},
		"no email":             {claims{"sub": "ada", "name": "Ada"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHost(t)
			h.newBrowser(t).signIn(t, test.account)
			if users := h.list(t); len(users) != 1 || isAdmin(users[0]) != test.want {
				t.Errorf("the users are %+v, want one, administrator: %t", users, test.want)
			}
		})
	}
}

func TestOnlyTheFirstSignInAppointsTheAdministrator(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b := h.newBrowser(t)
	b.signIn(t, ada.with(claims{"email": "before@example.com"}))
	b.signIn(t, ada)
	if users := h.list(t); isAdmin(users[0]) {
		t.Errorf("the second sign-in made %+v an administrator", users[0])
	}
}

func isAdmin(user identitycontracts.UserDto) bool {
	return slices.ContainsFunc(user.Roles, func(role identitycontracts.RoleDto) bool { return role.Name == "admin" })
}

func TestSimultaneousFirstSignInsMakeOneAdministrator(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	browsers, callbacks := make([]*browser, 6), make([]string, 6)
	for i := range browsers {
		browsers[i] = h.newBrowser(t)
		loginPage := browsers[i].follow(t, http.MethodGet, "/auth/login")
		callbacks[i] = "/auth/callback?" + h.provider.accept(t, loginPage, ada).Encode()
	}
	var visits sync.WaitGroup
	arrivals := make([]*testkit.Response, len(browsers))
	for i, b := range browsers {
		visits.Go(func() { arrivals[i] = b.visit(t, http.MethodGet, callbacks[i]) })
	}
	visits.Wait()

	users := h.list(t)
	if len(users) != 1 || !isAdmin(users[0]) || len(users[0].Roles) != 1 {
		t.Fatalf("the users are %+v, want one, administrator", users)
	}
	for i, arrival := range arrivals {
		if got := arrival.Header.Get("Location"); got != "/" {
			t.Errorf("a browser goes to %q, want /", got)
		}
		if got := browsers[i].user(t).ID; got != users[0].ID {
			t.Errorf("a browser is signed in as %v, want %v", got, users[0].ID)
		}
	}
}

func TestAnAccountWhoseEmailIsNotVerifiedIsRefused(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	for name, refused := range map[string]claims{
		"said so":  ada.with(claims{"email_verified": false}),
		"not said": ada.with(claims{"email_verified": nil}),
	} {
		b := h.newBrowser(t)
		if got, want := b.signIn(t, refused), errorPage(shared.CodeEmailNotVerified); got != want {
			t.Errorf("%s: the browser goes to %q, want %q", name, got, want)
		}
		b.wantNobody(t)
	}
	if users := h.list(t); len(users) > 0 {
		t.Errorf("the users are %+v, want none", users)
	}
}

func TestACallbackThatIsNotTheAnswerOfThisSignInSignsNobodyIn(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	otherKey := newKey(t)
	accepted := func(t *testing.T, b *browser) url.Values {
		t.Helper()
		return h.provider.accept(t, b.follow(t, http.MethodGet, "/auth/login"), ada)
	}
	for name, test := range map[string]struct {
		callback func(t *testing.T, b *browser) url.Values
		forge    func(idToken claims) *rsa.PrivateKey
		want     string
	}{
		"nothing":            {callback: func(*testing.T, *browser) url.Values { return url.Values{} }, want: shared.CodeSignInExpired},
		"of another browser": {callback: func(t *testing.T, _ *browser) url.Values { return accepted(t, h.newBrowser(t)) }, want: shared.CodeSignInExpired},
		"another state":      {callback: func(t *testing.T, b *browser) url.Values { return replaced(accepted(t, b), "state", "other") }, want: shared.CodeSignInExpired},
		"another code":       {callback: func(t *testing.T, b *browser) url.Values { return replaced(accepted(t, b), "code", "other") }, want: shared.CodeSignInFailed},
		"code of another attempt": {callback: func(t *testing.T, b *browser) url.Values {
			return replaced(accepted(t, b), "code", accepted(t, h.newBrowser(t)).Get("code"))
		}, want: shared.CodeSignInFailed},
		"refused by the user": {callback: func(t *testing.T, b *browser) url.Values {
			return replaced(replaced(accepted(t, b), "code", ""), "error", "access_denied")
		}, want: shared.CodeSignInFailed},
		"another nonce":       {callback: accepted, forge: func(token claims) *rsa.PrivateKey { token["nonce"] = "other"; return nil }, want: shared.CodeSignInFailed},
		"another application": {callback: accepted, forge: func(token claims) *rsa.PrivateKey { token["aud"] = "other"; return nil }, want: shared.CodeSignInFailed},
		"another provider":    {callback: accepted, forge: func(token claims) *rsa.PrivateKey { token["iss"] = "https://other.example"; return nil }, want: shared.CodeSignInFailed},
		"another account":     {callback: accepted, forge: func(token claims) *rsa.PrivateKey { token["sub"] = "bob"; return nil }, want: shared.CodeSignInFailed},
		"expired":             {callback: accepted, forge: func(token claims) *rsa.PrivateKey { token["exp"] = time.Now().Add(-time.Hour).Unix(); return nil }, want: shared.CodeSignInFailed},
		"forged signature":    {callback: accepted, forge: func(claims) *rsa.PrivateKey { return otherKey }, want: shared.CodeSignInFailed},
	} {
		// One after the other: they share the provider.
		b := h.newBrowser(t)
		h.provider.forge = test.forge
		if got, want := b.follow(t, http.MethodGet, "/auth/callback?"+test.callback(t, b).Encode()), errorPage(test.want); got != want {
			t.Errorf("%s: the browser goes to %q, want %q", name, got, want)
		}
		b.wantNobody(t)
	}
	if users := h.list(t); len(users) > 0 {
		t.Errorf("the users are %+v, want none", users)
	}
}

func replaced(query url.Values, name, value string) url.Values {
	query.Set(name, value)
	return query
}

func TestACallbackIsUsedOnce(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b := h.newBrowser(t)
	callback := "/auth/callback?" + h.provider.accept(t, b.follow(t, http.MethodGet, "/auth/login"), ada).Encode()
	b.follow(t, http.MethodGet, callback)
	if got, want := b.follow(t, http.MethodGet, callback), errorPage(shared.CodeSignInExpired); got != want {
		t.Errorf("the second time, the browser goes to %q, want %q", got, want)
	}
	if user := b.user(t); user.Name != "Ada Lovelace" {
		t.Errorf("the session is now that of %+v", user)
	}
}

func TestTwoTabsSignInAtTheSameTime(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b := h.newBrowser(t)
	first := b.follow(t, http.MethodGet, "/auth/login?returnUrl=/first")
	second := b.follow(t, http.MethodGet, "/auth/login?returnUrl=/second")
	for _, tab := range []struct{ loginPage, want string }{{first, "/first"}, {second, "/second"}} {
		if got := b.follow(t, http.MethodGet, "/auth/callback?"+h.provider.accept(t, tab.loginPage, ada).Encode()); got != tab.want {
			t.Errorf("the tab goes to %q, want %q", got, tab.want)
		}
	}
}

// Otherwise the provider would sign in again the account that was refused.
func TestAUserMayChooseAnotherAccount(t *testing.T) {
	t.Parallel()
	b := newHost(t).newBrowser(t)
	for address, want := range map[string]string{"/auth/login": "", "/auth/login?selectAccount=true": "select_account"} {
		loginPage, err := url.Parse(b.follow(t, http.MethodGet, address))
		if err != nil {
			t.Fatal(err)
		}
		if got := loginPage.Query().Get("prompt"); got != want {
			t.Errorf("%s asks the provider to prompt for %q, want %q", address, got, want)
		}
	}
}

func TestSigningInWorksOnceTheProviderIsBack(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b := h.newBrowser(t)
	h.provider.setDown(true)
	if got, want := b.follow(t, http.MethodGet, "/auth/login"), errorPage(shared.CodeSignInFailed); got != want {
		t.Errorf("without the provider, the browser goes to %q, want %q", got, want)
	}
	h.provider.setDown(false)
	if got := b.signIn(t, ada); got != "/" {
		t.Errorf("with the provider, the browser goes to %q, want /", got)
	}
}

func TestSigningOutEndsTheSessionThenTheProviders(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b, other := h.newBrowser(t), h.newBrowser(t)
	b.signIn(t, ada)
	idToken := h.provider.tokens()[1]
	other.signIn(t, ada)
	before := b.request(t, http.MethodGet, "/")

	arrival, err := url.Parse(b.follow(t, http.MethodPost, "/auth/logout"))
	if err != nil {
		t.Fatal(err)
	}

	if got, want := arrival.Scheme+"://"+arrival.Host+arrival.Path, h.provider.URL+"/end-session"; got != want {
		t.Errorf("the browser goes to %q, want %q", got, want)
	}
	want := url.Values{"client_id": {clientID}, "id_token_hint": {idToken}, "post_logout_redirect_uri": {publicURL + "/"}}
	if got := arrival.Query(); !cmp.Equal(got, want) {
		t.Errorf("the provider receives %v, want %v", got, want)
	}
	b.wantNobody(t)
	if user, err := h.sessions.Authenticate(before); err != nil || user != (security.User{}) {
		t.Errorf("the cookie of before still gives %+v, %v", user, err)
	}
	if other.user(t).Name == "" {
		t.Error("the user's other browser was signed out too")
	}
}

func TestSigningOutWithoutASessionStillEndsTheProviders(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	arrival, err := url.Parse(h.newBrowser(t).follow(t, http.MethodPost, "/auth/logout"))
	if err != nil {
		t.Fatal(err)
	}
	want := url.Values{"client_id": {clientID}, "post_logout_redirect_uri": {publicURL + "/"}}
	if got := arrival.Query(); arrival.Path != "/end-session" || !cmp.Equal(got, want) {
		t.Errorf("the browser goes to %v, want the end of the provider's session with %v", arrival, want)
	}
}

// A link or an image of another site must not sign anybody out.
func TestSigningOutIsNotAVisit(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b := h.newBrowser(t)
	b.signIn(t, ada)
	b.visit(t, http.MethodGet, "/auth/logout").Want(t, http.StatusNotFound, nil)
	if b.user(t).Name == "" {
		t.Error("the user was signed out")
	}
}

func TestTheUserKnowsWhatSigningOutCouldNotDo(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	h.provider.setDown(true)
	b := h.newBrowser(t)
	cookie, err := h.sessions.Create(b.request(t, http.MethodGet, "/"), security.User{ID: uuid.NewV7(), Name: "Ada"}, "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	b.jar.SetCookies(b.request(t, http.MethodGet, "/").URL, []*http.Cookie{cookie})

	if got, want := b.follow(t, http.MethodPost, "/auth/logout"), errorPage(shared.CodeSignOutIncomplete); got != want {
		t.Errorf("without the provider, the browser goes to %q, want %q", got, want)
	}
	b.wantNobody(t)

	b.jar.SetCookies(b.request(t, http.MethodGet, "/").URL, []*http.Cookie{cookie})
	if err := h.db.Close(); err != nil {
		t.Fatal(err)
	}
	if got, want := b.follow(t, http.MethodPost, "/auth/logout"), errorPage(shared.CodeSignOutFailed); got != want {
		t.Errorf("without the database, the browser goes to %q, want %q", got, want)
	}
	if cookies := b.jar.Cookies(b.request(t, http.MethodGet, "/").URL); len(cookies) != 1 {
		t.Error("the browser lost the cookie of a session that goes on")
	}
}

func TestTheCurrentUserKnowsTheirPermissions(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	h.Do(t, http.MethodGet, currentUserPath, nil).WantProblem(t, http.StatusUnauthorized, security.CodeUnauthenticated)

	administrator, other := h.newBrowser(t), h.newBrowser(t)
	administrator.signIn(t, ada)
	other.signIn(t, claims{"sub": "bob", "name": "Bob"})
	for _, test := range []struct {
		user        security.User
		permissions []string
	}{
		{administrator.user(t), []string{
			"Identity.Users", "Identity.Users.ManageRoles",
			"Identity.Roles", "Identity.Roles.Create", "Identity.Roles.Update", "Identity.Roles.Delete",
			"PermissionManagement.Grant",
		}},
		{other.user(t), []string{}},
	} {
		var got contracts.CurrentUserDto
		h.As(test.user).Do(t, http.MethodGet, currentUserPath, nil).Want(t, http.StatusOK, &got)
		want := contracts.CurrentUserDto{ID: test.user.ID, Name: test.user.Name, Email: test.user.Email, Permissions: test.permissions}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("the current user differs (-want +got):\n%s", diff)
		}
	}
}

// usersOfIdentity is identity's contract, which fails to appoint the administrator
// when the test wants.
type usersOfIdentity struct {
	identitycontracts.UserIntegrationService
	fail bool
}

func (u *usersOfIdentity) AssignAdminRole(ctx context.Context, id uuid.UUID) error {
	if u.fail {
		return errors.New("no role today")
	}
	return u.UserIntegrationService.AssignAdminRole(ctx, id)
}

func TestAFailedAppointmentIsMadeAtTheNextSignIn(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b := h.newBrowser(t)
	h.users.fail = true
	if got, want := b.signIn(t, ada), errorPage(shared.CodeSignInFailed); got != want {
		t.Errorf("the browser goes to %q, want %q", got, want)
	}
	b.wantNobody(t)
	h.users.fail = false
	b.signIn(t, ada)
	if users := h.list(t); len(users) != 1 || !isAdmin(users[0]) {
		t.Errorf("the users are %+v, want one, administrator", users)
	}
}

// The host and the provider rarely have the very same time.
func TestSigningInAcceptsAClockThatIsALittleWrong(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	for _, late := range []time.Duration{-time.Minute, time.Minute} {
		h.provider.forge = func(token claims) *rsa.PrivateKey {
			token["iat"] = time.Now().Add(late).Unix()
			token["exp"] = time.Now().Add(late + 30*time.Second).Unix()
			return nil
		}
		if got := h.newBrowser(t).signIn(t, ada); got != "/" {
			t.Errorf("with a clock wrong by %v, the browser goes to %q", late, got)
		}
	}
}

func TestASlowProviderDoesNotMakeUsersQueue(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	first, second := h.newBrowser(t), h.newBrowser(t)
	waiting, release := make(chan struct{}), make(chan struct{})
	h.provider.slow = func() { close(waiting); <-release }
	var visits sync.WaitGroup
	visits.Go(func() { first.host.Send(first.request(t, http.MethodGet, "/auth/login")) })
	<-waiting

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	response := h.Send(second.request(t, http.MethodGet, "/auth/login").WithContext(ctx))
	if got := response.Header.Get("Location"); !strings.HasPrefix(got, h.provider.URL) || ctx.Err() != nil {
		t.Errorf("while another user waits, the browser goes to %q (%v)", got, ctx.Err())
	}
	close(release)
	visits.Wait()
}

// Their cookies would make the requests of the browser too large for a gateway.
func TestSignInsLeftUnfinishedDoNotPileUp(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b := h.newBrowser(t)
	var loginPage string
	for range 50 {
		loginPage = b.follow(t, http.MethodGet, "/auth/login")
		if cookies := b.jar.Cookies(b.request(t, http.MethodGet, "/").URL); len(cookies) > 5 {
			t.Fatalf("the browser keeps %d cookies", len(cookies))
		}
	}
	if got := b.follow(t, http.MethodGet, "/auth/callback?"+h.provider.accept(t, loginPage, ada).Encode()); got != "/" {
		t.Errorf("the last sign-in goes to %q, want /", got)
	}
}

func TestTheLogsSayNothingOfTheAccount(t *testing.T) {
	t.Parallel()
	h := newHost(t)
	b := h.newBrowser(t)
	if got, want := b.signIn(t, ada.with(claims{"email_verified": 12})), errorPage(shared.CodeSignInFailed); got != want {
		t.Errorf("with an answer that makes no sense, the browser goes to %q, want %q", got, want)
	}
	logs := h.logs.String()
	if !strings.Contains(logs, shared.CodeSignInFailed) {
		t.Errorf("the failure is not logged: %s", logs)
	}
	if strings.Contains(logs, "ada@example.com") || strings.Contains(logs, "Lovelace") {
		t.Errorf("the logs hold personal data: %s", logs)
	}
}

func TestTheConfigurationIsChecked(t *testing.T) {
	t.Parallel()
	if _, err := account.New(account.Config{}); err == nil {
		t.Error("New accepts a configuration without services")
	}
	complete := account.SignInConfig{PublicURL: publicURL, Issuer: "https://id.example.com", ClientID: clientID, ClientSecret: clientSecret}
	with := func(change func(*account.SignInConfig)) account.SignInConfig {
		changed := complete
		change(&changed)
		return changed
	}
	for name, test := range map[string]struct {
		config account.SignInConfig
		valid  bool
	}{
		"complete":             {complete, true},
		"nobody can sign in":   {account.SignInConfig{}, true},
		"an administrator":     {with(func(c *account.SignInConfig) { c.FirstAdminEmail = "ada@example.com" }), true},
		"not an email":         {with(func(c *account.SignInConfig) { c.FirstAdminEmail = "ada" }), false},
		"no public URL":        {with(func(c *account.SignInConfig) { c.PublicURL = "" }), false},
		"no issuer":            {with(func(c *account.SignInConfig) { c.Issuer = "" }), false},
		"no client":            {with(func(c *account.SignInConfig) { c.ClientID = "" }), false},
		"no secret":            {with(func(c *account.SignInConfig) { c.ClientSecret = "" }), false},
		"a slash at the end":   {with(func(c *account.SignInConfig) { c.PublicURL = publicURL + "/" }), false},
		"a path":               {with(func(c *account.SignInConfig) { c.PublicURL = publicURL + "/app" }), false},
		"no scheme":            {with(func(c *account.SignInConfig) { c.PublicURL = "app.example.com" }), false},
		"the scheme of a file": {with(func(c *account.SignInConfig) { c.PublicURL = "file://app.example.com" }), false},
	} {
		_, err := account.New(account.Config{
			UnitOfWork: &uow.Runner{}, Users: &usersOfIdentity{}, Permissions: noPermission{}, Sessions: &session.Store{},
			Logger: slog.New(slog.DiscardHandler), SignIn: test.config,
		})
		if (err == nil) != test.valid {
			t.Errorf("%s: New returned %v", name, err)
		}
	}
}

type noPermission struct{}

func (noPermission) GetGrantedNames(context.Context, uuid.UUID) ([]string, error) { return nil, nil }
