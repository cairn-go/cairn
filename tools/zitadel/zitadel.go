// Package zitadel calls the API of a Zitadel, for the commands that prepare it: zitadelapp,
// and those that an application writes for its own needs.
package zitadel

import (
	"bytes"
	"cmp"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"time"
)

// Config says which Zitadel to call, and as whom.
type Config struct {
	// URL is Zitadel's address as browsers see it, which is also its issuer.
	URL string
	// User and Key are a system user of Zitadel, given to it by its configuration.
	User string
	Key  *rsa.PrivateKey

	// Patience is how long to keep calling a Zitadel that is unavailable, and
	// Pause the time between two calls.
	Patience time.Duration
	Pause    time.Duration
}

// ReadConfig reads the configuration of a command from its environment: ZITADEL_URL,
// ZITADEL_SYSTEM_USER and ZITADEL_SYSTEM_USER_KEY, the key in PEM. The command runs while
// Zitadel may still be starting: it calls again for a minute.
func ReadConfig(getenv func(name string) string) (Config, error) {
	key, err := readKey(getenv("ZITADEL_SYSTEM_USER_KEY"))
	if err != nil {
		return Config{}, fmt.Errorf("read ZITADEL_SYSTEM_USER_KEY: %w", err)
	}
	return Config{
		URL: getenv("ZITADEL_URL"), User: getenv("ZITADEL_SYSTEM_USER"), Key: key,
		Patience: time.Minute, Pause: 500 * time.Millisecond,
	}, nil
}

// Client calls Zitadel's API in JSON.
type Client struct {
	url          string
	token        string
	organization string
	http         *http.Client

	until time.Time // when to stop calling an unavailable Zitadel
	pause time.Duration
}

// New returns a client that is signed in for ten minutes.
func New(config Config) (*Client, error) {
	token, err := systemToken(config.User, config.URL, config.Key, time.Now())
	if err != nil {
		return nil, fmt.Errorf("sign in to Zitadel: %w", err)
	}
	return &Client{
		url: config.URL, token: token, http: &http.Client{Timeout: 30 * time.Second},
		until: time.Now().Add(config.Patience), pause: config.Pause,
	}, nil
}

// In returns a client whose calls are about an organization, for the API that takes it from
// a header.
func (c *Client) In(organization string) *Client {
	inside := *c
	inside.organization = organization
	return &inside
}

// DefaultOrganization returns the id of the organization of those who sign in without naming one.
func (c *Client) DefaultOrganization(ctx context.Context) (string, error) {
	var found struct {
		Org struct {
			ID string `json:"id"`
		} `json:"org"`
	}
	if err := c.Call(ctx, http.MethodGet, "/admin/v1/orgs/default", nil, &found); err != nil {
		return "", fmt.Errorf("find the default organization: %w", err)
	}
	return found.Org.ID, nil
}

// A RefusalError is what Zitadel answers instead of doing what it is asked.
type RefusalError struct {
	Status  int    `json:"-"`
	Code    any    `json:"code"` // a name, or a number in the older APIs
	Message string `json:"message"`
}

func (r *RefusalError) Error() string {
	return fmt.Sprintf("Zitadel answered %d: %v: %s", r.Status, r.Code, cmp.Or(r.Message, "no message"))
}

// IsRefusal tells whether err is an answer of Zitadel with this code.
func IsRefusal(err error, code string) bool {
	refused, ok := errors.AsType[*RefusalError](err)
	return ok && refused.Code == code
}

// Post is Call with the method of most of the API.
func (c *Client) Post(ctx context.Context, path string, body, answer any) error {
	return c.Call(ctx, http.MethodPost, path, body, answer)
}

// Call sends body, if there is one, and reads the answer, unless it is nil.
func (c *Client) Call(ctx context.Context, method, path string, body, answer any) error {
	var content []byte
	if body != nil {
		var err error
		if content, err = json.Marshal(body); err != nil {
			return fmt.Errorf("encode the request: %w", err)
		}
	}
	received, err := c.send(ctx, method, c.url+path, "application/json", content)
	if err != nil || answer == nil {
		return err
	}
	if err = json.Unmarshal(received, answer); err != nil {
		return fmt.Errorf("read the answer: %w", err)
	}
	return nil
}

// Upload sends a file to the API of the assets.
func (c *Client) Upload(ctx context.Context, path, name string, content []byte) error {
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreateFormFile("file", name)
	if err == nil {
		_, err = part.Write(content)
	}
	if err = errors.Join(err, writer.Close()); err != nil {
		return fmt.Errorf("build the form: %w", err)
	}
	_, err = c.send(ctx, http.MethodPost, c.url+path, writer.FormDataContentType(), form.Bytes())
	return err
}

// Download returns a file that Zitadel gives the whole address of.
func (c *Client) Download(ctx context.Context, address string) ([]byte, error) {
	return c.send(ctx, http.MethodGet, address, "", nil)
}

// send sends again while Zitadel is unavailable: it says that it is ready a
// moment before its API is.
func (c *Client) send(ctx context.Context, method, address, contentType string, content []byte) ([]byte, error) {
	for {
		received, err := c.sendOnce(ctx, method, address, contentType, content)
		refused, ok := errors.AsType[*RefusalError](err)
		if !ok || refused.Status != http.StatusServiceUnavailable || time.Now().After(c.until) {
			return received, err
		}
		select {
		case <-ctx.Done():
			return nil, errors.Join(err, ctx.Err())
		case <-time.After(c.pause):
		}
	}
}

func (c *Client) sendOnce(ctx context.Context, method, address, contentType string, content []byte) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("build the request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if c.organization != "" {
		request.Header.Set("X-Zitadel-Orgid", c.organization)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call Zitadel: %w", err)
	}
	received, err := io.ReadAll(response.Body)
	if err = errors.Join(err, response.Body.Close()); err != nil {
		return nil, fmt.Errorf("read the answer: %w", err)
	}

	if response.StatusCode != http.StatusOK {
		refused := &RefusalError{Status: response.StatusCode}
		if json.Unmarshal(received, refused) != nil {
			refused.Message = string(received)
		}
		return nil, refused
	}
	return received, nil
}

// readKey reads the private key of a system user, in PEM.
func readKey(content string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(content))
	if block == nil {
		return nil, errors.New("it holds no PEM block")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse the key: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("an RSA key is needed, not %T", parsed)
	}
	return key, nil
}

// systemToken returns the JWT by which a system user calls Zitadel.
func systemToken(user, audience string, key *rsa.PrivateKey, now time.Time) (string, error) {
	claims, err := json.Marshal(map[string]any{
		"iss": user,
		"sub": user,
		"aud": audience,
		"iat": now.Unix(),
		"exp": now.Add(10 * time.Minute).Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("encode the claims: %w", err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	signed := encode([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + encode(claims)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign the token: %w", err)
	}
	return signed + "." + encode(signature), nil
}
