package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// npm asks the registry what "npm publish" does not say before it is too late.
type npm struct {
	registry string
	// identityURL gives the identity of the job in GitHub Actions, to who has identityAuth.
	identityURL, identityAuth string
}

// integrity returns the sum of a package at this version, empty if npm does not have it. The
// package itself must exist.
func (n npm) integrity(ctx context.Context, name, version string) (string, error) {
	var known struct {
		Versions map[string]struct {
			Dist struct{ Integrity string }
		}
	}
	status, err := ask(ctx, http.MethodGet, n.registry+"/"+url.PathEscape(name), "", &known)
	if status == http.StatusNotFound {
		return "", errors.New("npm does not have this package: create it, then its trusted publisher")
	}
	if err != nil {
		return "", err
	}
	found, ok := known.Versions[version]
	if ok && found.Dist.Integrity == "" {
		return "", fmt.Errorf("npm gives no sum for %s", version)
	}
	return found.Dist.Integrity, nil
}

// trusts checks that npm lets this job publish the package, by the exchange that "npm
// publish" starts with. The token that it gives is not kept.
func (n npm) trusts(ctx context.Context, name string) error {
	if n.identityURL == "" || n.identityAuth == "" {
		return errors.New("this only runs in GitHub Actions, in a job with the permission id-token: write")
	}
	registry, err := url.Parse(n.registry)
	if err != nil {
		return err
	}
	address, err := url.Parse(n.identityURL)
	if err != nil {
		return err
	}
	query := address.Query()
	query.Set("audience", "npm:"+registry.Hostname())
	address.RawQuery = query.Encode()
	var identity struct{ Value string }
	if _, err := ask(ctx, http.MethodGet, address.String(), n.identityAuth, &identity); err != nil {
		return fmt.Errorf("ask GitHub for the identity of the job: %w", err)
	}

	var exchanged struct{ Token string }
	if _, err := ask(ctx, http.MethodPost, n.registry+"/-/npm/v1/oidc/token/exchange/package/"+url.PathEscape(name), identity.Value, &exchanged); err != nil {
		return fmt.Errorf("npm does not trust this workflow for the package, see its trusted publisher: %w", err)
	}
	if exchanged.Token == "" {
		return errors.New("npm gave no token to publish the package")
	}
	return nil
}

// ask sends a request, reads its answer in into, and returns its status. No error holds the
// token, nor the address, which may hold one.
func ask(ctx context.Context, method, address, token string, into any) (int, error) {
	request, err := http.NewRequestWithContext(ctx, method, address, http.NoBody)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Accept", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return 0, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return response.StatusCode, fmt.Errorf("%s answered %s", request.URL.Host, response.Status)
	}
	return response.StatusCode, json.NewDecoder(response.Body).Decode(into)
}
