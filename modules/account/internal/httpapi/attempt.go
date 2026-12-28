package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// attemptCookie comes before the state in the name of a cookie: each tab that
	// signs in has its own. Browsers only accept the prefix __Host- from this very
	// host, over HTTPS or on localhost.
	attemptCookie = "__Host-signin-"
	// attemptLifetime leaves the time to create an account and verify its email.
	attemptLifetime = time.Hour
	// maxAttempts and maxReturnURL keep the cookies within what a gateway accepts.
	maxAttempts  = 5
	maxReturnURL = 1024
)

// An attempt is what the browser keeps while the user is on the login page. Coming
// back with the state that names its cookie proves that the callback answers a
// sign-in begun in this browser.
type attempt struct {
	Nonce     string `json:"nonce"`
	Verifier  string `json:"verifier"`
	ReturnURL string `json:"returnUrl"`
}

// keepAttempt gives the attempt to the browser. It first removes those of before when
// there are too many: they were left unfinished, and nothing tells their age.
func keepAttempt(w http.ResponseWriter, r *http.Request, state string, waiting attempt) error {
	value, err := json.Marshal(waiting)
	if err != nil {
		return err
	}
	var others []string
	for _, cookie := range r.Cookies() {
		if other, ok := strings.CutPrefix(cookie.Name, attemptCookie); ok {
			others = append(others, other)
		}
	}
	if len(others) >= maxAttempts {
		for _, other := range others {
			http.SetCookie(w, newAttemptCookie(other, "", -1))
		}
	}
	http.SetCookie(w, newAttemptCookie(state, base64.RawURLEncoding.EncodeToString(value), int(attemptLifetime/time.Second)))
	return nil
}

// takeAttempt returns the attempt of this state, and removes it from the browser. It
// tells whether there is one.
func takeAttempt(w http.ResponseWriter, r *http.Request, state string) (waiting attempt, ok bool) {
	cookie, err := r.Cookie(attemptCookie + state)
	if state == "" || err != nil {
		return attempt{}, false
	}
	http.SetCookie(w, newAttemptCookie(state, "", -1))
	value, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil || json.Unmarshal(value, &waiting) != nil || waiting.Nonce == "" || waiting.Verifier == "" {
		return attempt{}, false
	}
	return waiting, true
}

// newAttemptCookie returns the cookie of an attempt. A negative maxAge removes it.
func newAttemptCookie(state, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     attemptCookie + state,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

// localPath returns address when it is a path of this site, and the home page
// otherwise. Browsers read "//host" and "/\host" as another site, and leave tabs and
// line breaks out before they read an address.
func localPath(address string) string {
	const home = "/"
	if len(address) > maxReturnURL || !strings.HasPrefix(address, "/") || strings.HasPrefix(address, "//") ||
		strings.ContainsFunc(address, func(char rune) bool { return char == '\\' || char < ' ' || char == 0x7f }) {
		return home
	}
	if parsed, err := url.Parse(address); err != nil || parsed.IsAbs() || parsed.Host != "" {
		return home
	}
	return address
}
