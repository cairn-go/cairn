package testkit

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/web"
)

// A Client calls the HTTP API of a host in process, for one user or anonymously.
// Several goroutines may use it.
type Client struct {
	handler http.Handler
	user    security.User
}

// NewClient returns an anonymous client of any host. For [Client.As] to work, the
// host must find its users with [Authenticator].
func NewClient(handler http.Handler) *Client { return &Client{handler: handler} }

// As returns a client of the same host whose requests are user's, anonymous for
// the zero User.
func (c *Client) As(user security.User) *Client { return &Client{handler: c.handler, user: user} }

// Do sends a request with body in JSON, or without a body when it is nil. It may
// be called from any goroutine, unlike the methods of [Response], which end the test.
func (c *Client) Do(tb testing.TB, method, path string, body any) *Response {
	tb.Helper()
	var content io.Reader = http.NoBody
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			tb.Errorf("testkit: write the body of %s %s: %v", method, path, err)
			return &Response{}
		}
		content = bytes.NewReader(encoded)
	}
	request := httptest.NewRequestWithContext(tb.Context(), method, path, content)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	return c.Send(request)
}

// Send sends a request that [Client.Do] cannot write, such as an upload.
func (c *Client) Send(request *http.Request) *Response {
	recorder := httptest.NewRecorder()
	c.handler.ServeHTTP(recorder, request.WithContext(context.WithValue(request.Context(), clientUserKey{}, c.user)))
	// recorder.Header() also has the headers set too late to be sent.
	sent := recorder.Result()
	return &Response{Status: sent.StatusCode, Header: sent.Header, Body: recorder.Body.Bytes()}
}

// clientUserKey is apart from the key of cairn/security: a host that does not
// authenticate its requests must see them as anonymous.
type clientUserKey struct{}

// Authenticator finds the user that a [Client] gives to its requests. It stands
// in for the session in a host under test.
type Authenticator struct{}

var _ security.Authenticator = Authenticator{}

// Authenticate implements [security.Authenticator].
func (Authenticator) Authenticate(r *http.Request) (security.User, error) {
	user, _ := r.Context().Value(clientUserKey{}).(security.User)
	return user, nil
}

// A Response is the answer to a request.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Want ends the test unless the answer has this status, then reads its body, in
// JSON, into the value that into points to, whose former content is lost. A nil
// into leaves the body unread.
func (r *Response) Want(tb testing.TB, status int, into any) {
	tb.Helper()
	if r.Status != status {
		tb.Fatalf("the request answered %d, want %d: %s", r.Status, status, r.Body)
	}
	if into == nil {
		return
	}
	if target := reflect.ValueOf(into); target.Kind() == reflect.Pointer && !target.IsNil() {
		target.Elem().SetZero() // or a field missing from the answer would go unseen
	}
	if err := json.Unmarshal(r.Body, into); err != nil {
		tb.Fatalf("read the answer: %v: %s", err, r.Body)
	}
}

// WantProblem ends the test unless the answer is an error with this status and
// this code. It returns the error, for its details.
func (r *Response) WantProblem(tb testing.TB, status int, code string) web.ProblemError {
	tb.Helper()
	var problem web.ProblemError
	r.Want(tb, status, &problem)
	if problem.Code != code {
		tb.Fatalf("the error has the code %q, want %q: %s", problem.Code, code, r.Body)
	}
	return problem
}
