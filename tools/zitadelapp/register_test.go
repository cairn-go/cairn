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
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestAnApplicationIsRegisteredUnderItsOwnNameAndIdentifiers(t *testing.T) {
	zitadel := startZitadel(t)
	settings, err := readSettings(zitadel.environment(t))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}
	// The second time is the next start of the environment.
	for range 2 {
		if err := register(t.Context(), settings); err != nil {
			t.Fatalf("register: %v", err)
		}
	}

	if want := (named{ID: "shop", Name: "The shop"}); zitadel.project != want {
		t.Errorf("the project is %+v, want %+v", zitadel.project, want)
	}
	if want := (named{ID: "shop-host", Name: "The shop's host"}); zitadel.application != want {
		t.Errorf("the application is %+v, want %+v", zitadel.application, want)
	}
	if want := []string{"http://localhost:8080/auth/callback"}; !slices.Equal(zitadel.redirectURIs, want) {
		t.Errorf("redirect URIs are %v, want %v", zitadel.redirectURIs, want)
	}
	if want := []string{"http://localhost:8080/"}; !slices.Equal(zitadel.postLogoutURIs, want) {
		t.Errorf("post-logout redirect URIs are %v, want %v", zitadel.postLogoutURIs, want)
	}
	got := readCredentials(t, settings.clientFile)
	if want := (credentials{ClientID: "client-1", ClientSecret: "secret-2"}); got != want {
		t.Errorf("credentials are %+v, want %+v", got, want)
	}
}

func TestWhatIsMissingFromTheEnvironmentIsSaidAtOnce(t *testing.T) {
	_, err := readSettings(func(name string) string {
		if name == "ZITADEL_PROJECT_ID" || name == "OIDC_CLIENT_FILE" {
			return "given"
		}
		return ""
	})
	want := "missing from the environment: ZITADEL_URL, ZITADEL_SYSTEM_USER, ZITADEL_PROJECT_NAME, ZITADEL_APPLICATION_ID, " +
		"ZITADEL_APPLICATION_NAME, OIDC_REDIRECT_URI, OIDC_POST_LOGOUT_REDIRECT_URI, ZITADEL_SYSTEM_USER_KEY"
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
}

func TestRegisterCreatesTheApplicationAndWritesItsCredentials(t *testing.T) {
	zitadel := startZitadel(t)
	settings := zitadel.settings(t)

	if err := register(t.Context(), settings); err != nil {
		t.Fatalf("register: %v", err)
	}

	got := readCredentials(t, settings.clientFile)
	if want := (credentials{ClientID: "client-1", ClientSecret: "secret-1"}); got != want {
		t.Errorf("credentials are %+v, want %+v", got, want)
	}
	info, err := os.Stat(settings.clientFile)
	if err != nil {
		t.Fatalf("look at the credentials file: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("the credentials file has mode %o, want 600", got)
	}
	if want := []string{"http://localhost:8080/auth/callback"}; !slices.Equal(zitadel.redirectURIs, want) {
		t.Errorf("redirect URIs are %v, want %v", zitadel.redirectURIs, want)
	}
	if want := []string{"http://localhost:8080/"}; !slices.Equal(zitadel.postLogoutURIs, want) {
		t.Errorf("post-logout redirect URIs are %v, want %v", zitadel.postLogoutURIs, want)
	}
}

func TestRegisterKeepsAnExistingApplicationUpToDate(t *testing.T) {
	zitadel := startZitadel(t)
	settings := zitadel.settings(t)
	if err := register(t.Context(), settings); err != nil {
		t.Fatalf("register: %v", err)
	}

	// The next start of the environment, with the credentials file lost and
	// another callback.
	if err := os.Remove(settings.clientFile); err != nil {
		t.Fatalf("remove the credentials file: %v", err)
	}
	settings.redirectURI = "http://localhost:8080/auth/other"
	if err := register(t.Context(), settings); err != nil {
		t.Fatalf("register again: %v", err)
	}

	got := readCredentials(t, settings.clientFile)
	if want := (credentials{ClientID: "client-1", ClientSecret: "secret-2"}); got != want {
		t.Errorf("credentials are %+v, want %+v", got, want)
	}
	if want := []string{"http://localhost:8080/auth/other"}; !slices.Equal(zitadel.redirectURIs, want) {
		t.Errorf("redirect URIs are %v, want %v", zitadel.redirectURIs, want)
	}
}

func TestRegisterMovesAnExistingApplicationToTheLoginV2(t *testing.T) {
	zitadel := startZitadel(t)
	settings := zitadel.settings(t)
	if err := register(t.Context(), settings); err != nil {
		t.Fatalf("register: %v", err)
	}
	zitadel.loginVersion = "loginV1"

	if err := register(t.Context(), settings); err != nil {
		t.Fatalf("register again: %v", err)
	}
	if zitadel.loginVersion != "loginV2" {
		t.Errorf("the application signs in with %s, want loginV2", zitadel.loginVersion)
	}
}

// Zitadel refuses an update that changes nothing.
func TestRegisterGivesANewSecretToAnUnchangedApplication(t *testing.T) {
	zitadel := startZitadel(t)
	settings := zitadel.settings(t)
	for start := range 3 {
		if err := register(t.Context(), settings); err != nil {
			t.Fatalf("register at start %d: %v", start+1, err)
		}
	}

	got := readCredentials(t, settings.clientFile)
	if want := (credentials{ClientID: "client-1", ClientSecret: "secret-3"}); got != want {
		t.Errorf("credentials are %+v, want %+v", got, want)
	}
}

func TestRegisterWaitsWhileZitadelIsStillStarting(t *testing.T) {
	zitadel := startZitadel(t)
	zitadel.unavailable = 2
	settings := zitadel.settings(t)

	if err := register(t.Context(), settings); err != nil {
		t.Fatalf("register: %v", err)
	}

	got := readCredentials(t, settings.clientFile)
	if want := (credentials{ClientID: "client-1", ClientSecret: "secret-1"}); got != want {
		t.Errorf("credentials are %+v, want %+v", got, want)
	}
}

func TestRegisterGivesUpWhenZitadelStaysUnavailable(t *testing.T) {
	zitadel := startZitadel(t)
	zitadel.unavailable = 1000
	settings := zitadel.settings(t)
	settings.zitadel.Patience = 20 * time.Millisecond

	err := register(t.Context(), settings)
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("registering gave %v, want Zitadel's last answer", err)
	}
}

func TestRegisterReportsWhatZitadelRefuses(t *testing.T) {
	zitadel := startZitadel(t)
	settings := zitadel.settings(t)
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate a key: %v", err)
	}
	settings.zitadel.Key = other

	err = register(t.Context(), settings)
	if err == nil || !strings.Contains(err.Error(), "unauthenticated") {
		t.Errorf("registering with an unknown key gave %v, want Zitadel's refusal", err)
	}
	if _, err := os.Stat(settings.clientFile); !os.IsNotExist(err) {
		t.Errorf("a credentials file was written: %v", err)
	}
}

func readCredentials(t *testing.T, path string) credentials {
	t.Helper()
	content, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read the credentials: %v", err)
	}
	var found credentials
	if err := json.Unmarshal(content, &found); err != nil {
		t.Fatalf("read the credentials: %v", err)
	}
	return found
}

// fakeZitadel answers the calls of the tool as Zitadel v4.23.2 does.
type fakeZitadel struct {
	server         *httptest.Server
	key            *rsa.PrivateKey
	project        named
	application    named
	redirectURIs   []string
	postLogoutURIs []string
	loginVersion   string
	secrets        int
	// unavailable is how many calls are still refused, as Zitadel does for a
	// moment after it says that it is ready.
	unavailable int
}

type named struct{ ID, Name string }

func startZitadel(t *testing.T) *fakeZitadel {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate a key: %v", err)
	}
	zitadel := &fakeZitadel{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /admin/v1/orgs/default", zitadel.defaultOrganization)
	mux.HandleFunc("POST /zitadel.project.v2.ProjectService/CreateProject", zitadel.createProject)
	mux.HandleFunc("POST /zitadel.application.v2.ApplicationService/CreateApplication", zitadel.createApplication)
	mux.HandleFunc("POST /zitadel.application.v2.ApplicationService/UpdateApplication", zitadel.updateApplication)
	mux.HandleFunc("POST /zitadel.application.v2.ApplicationService/GetApplication", zitadel.getApplication)
	mux.HandleFunc("POST /zitadel.application.v2.ApplicationService/GenerateClientSecret", zitadel.generateSecret)
	zitadel.server = httptest.NewServer(zitadel.authenticated(mux))
	t.Cleanup(zitadel.server.Close)
	return zitadel
}

// environment gives the settings of an application, as a caller of the tool does.
func (z *fakeZitadel) environment(t *testing.T) func(name string) string {
	t.Helper()
	key, err := x509.MarshalPKCS8PrivateKey(z.key)
	if err != nil {
		t.Fatalf("encode the key: %v", err)
	}
	variables := map[string]string{
		"ZITADEL_URL":                   z.server.URL,
		"ZITADEL_SYSTEM_USER":           "tool",
		"ZITADEL_SYSTEM_USER_KEY":       string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})),
		"ZITADEL_PROJECT_ID":            "shop",
		"ZITADEL_PROJECT_NAME":          "The shop",
		"ZITADEL_APPLICATION_ID":        "shop-host",
		"ZITADEL_APPLICATION_NAME":      "The shop's host",
		"OIDC_REDIRECT_URI":             "http://localhost:8080/auth/callback",
		"OIDC_POST_LOGOUT_REDIRECT_URI": "http://localhost:8080/",
		"OIDC_CLIENT_FILE":              filepath.Join(t.TempDir(), "zitadel", "client.json"),
	}
	return func(name string) string { return variables[name] }
}

func (z *fakeZitadel) settings(t *testing.T) settings {
	t.Helper()
	read, err := readSettings(z.environment(t))
	if err != nil {
		t.Fatalf("read the settings: %v", err)
	}
	read.zitadel.Pause = time.Millisecond
	return read
}

// authenticated only lets in a JWT signed by the system user's key.
func (z *fakeZitadel) authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if z.unavailable > 0 {
			z.unavailable--
			refuse(w, http.StatusServiceUnavailable, "unavailable")
			return
		}
		if !z.accepts(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")) {
			refuse(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (z *fakeZitadel) accepts(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(&z.key.PublicKey, crypto.SHA256, digest[:], signature) != nil {
		return false
	}
	content, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var claims struct {
		Issuer   string `json:"iss"`
		Subject  string `json:"sub"`
		Audience string `json:"aud"`
		Expires  int64  `json:"exp"`
	}
	return json.Unmarshal(content, &claims) == nil && claims.Issuer == "tool" && claims.Subject == "tool" &&
		claims.Audience == z.server.URL && time.Unix(claims.Expires, 0).After(time.Now())
}

func (z *fakeZitadel) defaultOrganization(w http.ResponseWriter, _ *http.Request) {
	answer(w, map[string]any{"org": map[string]any{"id": "org-1"}})
}

func (z *fakeZitadel) createProject(w http.ResponseWriter, r *http.Request) {
	var body struct{ OrganizationID, ProjectID, Name string }
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.OrganizationID != "org-1" || body.Name == "" {
		refuse(w, http.StatusBadRequest, "invalid_argument")
		return
	}
	if z.project.ID != "" {
		refuse(w, http.StatusConflict, "already_exists")
		return
	}
	z.project = named{ID: body.ProjectID, Name: body.Name}
	answer(w, map[string]any{"projectId": body.ProjectID})
}

type applicationBody struct {
	ProjectID         string
	ApplicationID     string
	Name              string
	OIDCConfiguration struct {
		RedirectURIs           []string
		PostLogoutRedirectURIs []string
		LoginVersion           map[string]struct{}
	}
}

func (z *fakeZitadel) createApplication(w http.ResponseWriter, r *http.Request) {
	var body applicationBody
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.ProjectID != z.project.ID || body.ApplicationID == "" || body.Name == "" {
		refuse(w, http.StatusBadRequest, "invalid_argument")
		return
	}
	if z.application.ID != "" {
		refuse(w, http.StatusBadRequest, "failed_precondition")
		return
	}
	z.application = named{ID: body.ApplicationID, Name: body.Name}
	z.configure(body)
	answer(w, map[string]any{
		"applicationId":     z.application.ID,
		"oidcConfiguration": map[string]any{"clientId": "client-1", "clientSecret": z.nextSecret()},
	})
}

func (z *fakeZitadel) updateApplication(w http.ResponseWriter, r *http.Request) {
	body, ok := z.known(w, r)
	if !ok {
		return
	}
	if slices.Equal(body.OIDCConfiguration.RedirectURIs, z.redirectURIs) &&
		slices.Equal(body.OIDCConfiguration.PostLogoutRedirectURIs, z.postLogoutURIs) &&
		z.loginVersion == loginVersion(body) {
		refuse(w, http.StatusBadRequest, "failed_precondition")
		return
	}
	z.configure(body)
	answer(w, map[string]any{})
}

func (z *fakeZitadel) getApplication(w http.ResponseWriter, r *http.Request) {
	if _, ok := z.known(w, r); ok {
		answer(w, map[string]any{"application": map[string]any{
			"applicationId": z.application.ID,
			"oidcConfiguration": map[string]any{
				"clientId": "client-1", "redirectUris": z.redirectURIs, "postLogoutRedirectUris": z.postLogoutURIs,
				"loginVersion": map[string]any{z.loginVersion: map[string]any{}},
			},
		}})
	}
}

func (z *fakeZitadel) generateSecret(w http.ResponseWriter, r *http.Request) {
	if _, ok := z.known(w, r); ok {
		answer(w, map[string]any{"clientSecret": z.nextSecret()})
	}
}

func (z *fakeZitadel) known(w http.ResponseWriter, r *http.Request) (applicationBody, bool) {
	var body applicationBody
	if json.NewDecoder(r.Body).Decode(&body) != nil || z.application.ID == "" || body.ApplicationID != z.application.ID || body.ProjectID != "" && body.ProjectID != z.project.ID {
		refuse(w, http.StatusNotFound, "not_found")
		return body, false
	}
	return body, true
}

func (z *fakeZitadel) configure(body applicationBody) {
	z.redirectURIs = body.OIDCConfiguration.RedirectURIs
	z.postLogoutURIs = body.OIDCConfiguration.PostLogoutRedirectURIs
	z.loginVersion = loginVersion(body)
}

func loginVersion(body applicationBody) string {
	for version := range body.OIDCConfiguration.LoginVersion {
		return version
	}
	return ""
}

func (z *fakeZitadel) nextSecret() string {
	z.secrets++
	return "secret-" + strconv.Itoa(z.secrets)
}

func answer(w http.ResponseWriter, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func refuse(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "message": "refused"})
}
