package account_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

const (
	clientID     = "the-application"
	clientSecret = "the secret of the application"
)

// claims are what the provider says of an account.
type claims map[string]any

// A provider stands in for Zitadel: an OpenID Connect provider that checks what the
// application sends it, as Zitadel does. The test plays the user on its login page.
type provider struct {
	*httptest.Server
	key *rsa.PrivateKey

	mu   sync.Mutex
	down bool
	// slow, when set, runs before the next answer on the provider's configuration.
	slow   func()
	grants map[string]grant // by code, and by access token
	// forge changes the claims of the next id tokens, or their signature.
	forge func(idToken claims) *rsa.PrivateKey
	// issued are the tokens given to the application.
	issued []string
}

// A grant is a sign-in that the user has accepted.
type grant struct {
	account     claims
	nonce       string
	challenge   string
	redirectURI string
}

func newProvider(t *testing.T) *provider {
	t.Helper()
	p := &provider{key: newKey(t), grants: map[string]grant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		p.mu.Lock()
		slow := p.slow
		p.slow = nil
		p.mu.Unlock()
		if slow != nil {
			slow()
		}
		answer(w, claims{
			"issuer": p.URL, "authorization_endpoint": p.URL + "/authorize", "token_endpoint": p.URL + "/token",
			"userinfo_endpoint": p.URL + "/userinfo", "jwks_uri": p.URL + "/keys", "end_session_endpoint": p.URL + "/end-session",
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, claims{"keys": []claims{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "key",
			"n": encode(p.key.N.Bytes()), "e": "AQAB",
		}}})
	})
	mux.HandleFunc("POST /token", p.token)
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		given, ok := p.grants[r.Header.Get("Authorization")]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		answer(w, given.account)
	})
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		down := p.down
		p.mu.Unlock()
		if down {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(p.Close)
	return p
}

// setDown makes every address of the provider fail, or work again.
func (p *provider) setDown(down bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = down
}

// accept signs an account in on the login page at address, where the application has
// sent the browser. It returns the query with which the browser goes back.
func (p *provider) accept(t *testing.T, address string, account claims) url.Values {
	t.Helper()
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatalf("the address of the login page: %v", err)
	}
	query := parsed.Query()
	if got := parsed.Scheme + "://" + parsed.Host + parsed.Path; got != p.URL+"/authorize" ||
		query.Get("client_id") != clientID || query.Get("response_type") != "code" || query.Get("code_challenge_method") != "S256" ||
		query.Get("state") == "" || query.Get("nonce") == "" {
		t.Fatalf("the browser was sent to %s, not to a sign-in with PKCE, state and nonce", address)
	}
	code := rand.Text()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.grants[code] = grant{
		account: account, nonce: query.Get("nonce"), challenge: query.Get("code_challenge"), redirectURI: query.Get("redirect_uri"),
	}
	return url.Values{"code": {code}, "state": {query.Get("state")}}
}

func (p *provider) token(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	code := r.PostFormValue("code")
	given, ok := p.grants[code]
	id, secret, _ := r.BasicAuth()
	id, _ = url.QueryUnescape(id)
	secret, _ = url.QueryUnescape(secret)
	verifier := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if !ok || id != clientID || secret != clientSecret || encode(verifier[:]) != given.challenge || r.PostFormValue("redirect_uri") != given.redirectURI {
		w.WriteHeader(http.StatusBadRequest)
		answer(w, claims{"error": "invalid_grant"})
		return
	}
	delete(p.grants, code)

	now := time.Now()
	idToken := claims{
		"iss": p.URL, "aud": clientID, "sub": given.account["sub"], "nonce": given.nonce,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
	key := p.key
	if p.forge != nil {
		if other := p.forge(idToken); other != nil {
			key = other
		}
	}
	accessToken, signed := rand.Text(), sign(key, idToken)
	p.grants["Bearer "+accessToken] = given
	p.issued = append(p.issued, accessToken, signed)
	answer(w, claims{"access_token": accessToken, "token_type": "Bearer", "expires_in": 3600, "id_token": signed})
}

// tokens returns the access and id tokens issued so far.
func (p *provider) tokens() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.issued...)
}

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate a key: %v", err)
	}
	return key
}

func sign(key *rsa.PrivateKey, content claims) string {
	text := encodeJSON(claims{"alg": "RS256", "kid": "key", "typ": "JWT"}) + "." + encodeJSON(content)
	sum := sha256.Sum256([]byte(text))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err) // a valid key and hash cannot fail
	}
	return text + "." + encode(signature)
}

func encodeJSON(content claims) string {
	text, err := json.Marshal(content)
	if err != nil {
		panic(err) // the tests only have plain values
	}
	return encode(text)
}

func encode(content []byte) string { return base64.RawURLEncoding.EncodeToString(content) }

func answer(w http.ResponseWriter, body claims) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

// with returns the claims with others, and without those that are nil.
func (c claims) with(others claims) claims {
	changed := maps.Clone(c)
	maps.Copy(changed, others)
	maps.DeleteFunc(changed, func(_ string, value any) bool { return value == nil })
	return changed
}
