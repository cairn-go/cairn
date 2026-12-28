package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// administrator is the only account of the stand-in of Zitadel.
const administrator = "ada@example.com"

// zitadel stands in for Zitadel, for as much as the trial needs: the calls by which
// zitadelapp registers an application, and an OpenID Connect provider that signs its only
// account in at once, for the application that was registered.
type zitadel struct {
	*httptest.Server
	key *rsa.PrivateKey

	mu           sync.Mutex
	name         string // of the application, once it is registered
	clientID     string
	clientSecret string
	redirectURIs []string
	// signIns are those that wait for their token, by code, then by access token.
	signIns map[string]url.Values
}

func startZitadel() (*zitadel, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	z := &zitadel{key: key, signIns: map[string]url.Values{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /admin/v1/orgs/default", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"org": map[string]string{"id": "shops"}})
	})
	mux.HandleFunc("POST /zitadel.project.v2.ProjectService/CreateProject", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{})
	})
	mux.HandleFunc("POST /zitadel.application.v2.ApplicationService/GetApplication", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusNotFound, map[string]any{"code": "not_found"})
	})
	mux.HandleFunc("POST /zitadel.application.v2.ApplicationService/CreateApplication", z.createApplication)
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{
			"issuer": z.URL, "authorization_endpoint": z.URL + "/authorize", "token_endpoint": z.URL + "/token",
			"userinfo_endpoint": z.URL + "/userinfo", "jwks_uri": z.URL + "/keys", "end_session_endpoint": z.URL + "/end-session",
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "key", "n": encode(z.key.N.Bytes()), "e": "AQAB",
		}}})
	})
	mux.HandleFunc("GET /authorize", z.authorize)
	mux.HandleFunc("POST /token", z.token)
	mux.HandleFunc("GET /userinfo", z.userInfo)
	z.Server = httptest.NewServer(mux)
	return z, nil
}

// systemUserKey is the key of the tools, in PEM. Any will do: nothing here checks it, unlike
// the tests of zitadelapp.
func (z *zitadel) systemUserKey() (string, error) {
	key, err := x509.MarshalPKCS8PrivateKey(z.key)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})), nil
}

// registered returns the name of the application, empty until it is registered.
func (z *zitadel) registered() string {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.name
}

func (z *zitadel) createApplication(w http.ResponseWriter, r *http.Request) {
	var asked struct {
		Name              string
		OIDCConfiguration struct{ RedirectURIs []string }
	}
	if err := json.NewDecoder(r.Body).Decode(&asked); err != nil {
		answer(w, http.StatusBadRequest, map[string]any{"code": "invalid_argument", "message": err.Error()})
		return
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	z.name, z.redirectURIs = asked.Name, asked.OIDCConfiguration.RedirectURIs
	z.clientID, z.clientSecret = rand.Text(), rand.Text()
	answer(w, http.StatusOK, map[string]any{
		"oidcConfiguration": map[string]string{"clientId": z.clientID, "clientSecret": z.clientSecret},
	})
}

// authorize is the login page: it sends the browser back at once.
func (z *zitadel) authorize(w http.ResponseWriter, r *http.Request) {
	asked := r.URL.Query()
	z.mu.Lock()
	defer z.mu.Unlock()
	if asked.Get("client_id") != z.clientID || !slices.Contains(z.redirectURIs, asked.Get("redirect_uri")) {
		http.Error(w, "this application is not registered", http.StatusBadRequest)
		return
	}
	code := rand.Text()
	z.signIns[code] = asked
	back := url.Values{"code": {code}, "state": {asked.Get("state")}}
	http.Redirect(w, r, asked.Get("redirect_uri")+"?"+back.Encode(), http.StatusSeeOther) //nolint:gosec // one of the registered addresses
}

func (z *zitadel) token(w http.ResponseWriter, r *http.Request) {
	code, verifier := r.PostFormValue("code"), sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	id, secret, _ := r.BasicAuth()
	z.mu.Lock()
	defer z.mu.Unlock()
	asked, ok := z.signIns[code]
	if !ok || id != z.clientID || secret != z.clientSecret || asked.Get("code_challenge") != encode(verifier[:]) {
		answer(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
		return
	}
	delete(z.signIns, code)
	access := rand.Text()
	z.signIns[access] = asked

	now := time.Now()
	idToken, err := z.sign(map[string]any{
		"iss": z.URL, "aud": z.clientID, "sub": "ada", "nonce": asked.Get("nonce"), "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	if err != nil {
		answer(w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		return
	}
	answer(w, http.StatusOK, map[string]any{"access_token": access, "token_type": "Bearer", "expires_in": 3600, "id_token": idToken})
}

func (z *zitadel) userInfo(w http.ResponseWriter, r *http.Request) {
	z.mu.Lock()
	_, ok := z.signIns[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	z.mu.Unlock()
	if !ok {
		answer(w, http.StatusUnauthorized, map[string]any{"error": "invalid_token"})
		return
	}
	answer(w, http.StatusOK, map[string]any{"sub": "ada", "name": "Ada Lovelace", "email": administrator, "email_verified": true})
}

func (z *zitadel) sign(claims map[string]any) (string, error) {
	content, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	text := encode([]byte(`{"alg":"RS256","kid":"key","typ":"JWT"}`)) + "." + encode(content)
	sum := sha256.Sum256([]byte(text))
	signature, err := rsa.SignPKCS1v15(rand.Reader, z.key, crypto.SHA256, sum[:])
	return text + "." + encode(signature), err
}

func encode(content []byte) string { return base64.RawURLEncoding.EncodeToString(content) }

func answer(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
