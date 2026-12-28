package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/cairn-go/cairn/tools/zitadel"
)

const (
	projects     = "/zitadel.project.v2.ProjectService/"
	applications = "/zitadel.application.v2.ApplicationService/"
)

type settings struct {
	zitadel zitadel.Config

	// The ids are the caller's, so that registering again finds the same project and
	// application. The names are only for people.
	projectID       string
	projectName     string
	applicationID   string
	applicationName string

	redirectURI   string
	postLogoutURI string
	// clientFile is where the application's credentials go.
	clientFile string
}

// credentials is the content of the client file.
type credentials struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

// register registers the application, or brings the existing one up to date, and
// writes its credentials. Zitadel tells a secret only once, so an existing
// application gets a new one rather than depending on the file of an earlier run.
func register(ctx context.Context, s settings) error {
	api, err := zitadel.New(s.zitadel)
	if err != nil {
		return err
	}
	registry := &registry{api}
	organization, err := api.DefaultOrganization(ctx)
	if err != nil {
		return err
	}

	err = api.Post(ctx, projects+"CreateProject", map[string]any{
		"organizationId": organization,
		"projectId":      s.projectID,
		"name":           s.projectName,
	}, nil)
	if err != nil && !zitadel.IsRefusal(err, "already_exists") {
		return fmt.Errorf("create the project: %w", err)
	}

	found, err := registry.application(ctx, s.applicationID)
	switch {
	case zitadel.IsRefusal(err, "not_found"):
		found, err = registry.createApplication(ctx, s)
	case err == nil:
		found.ClientSecret, err = registry.renewApplication(ctx, s, found)
	}
	if err != nil {
		return err
	}
	return writeCredentials(s.clientFile, found.credentials)
}

// registry is where Zitadel keeps the application.
type registry struct {
	api *zitadel.Client
}

type oidcConfiguration struct {
	RedirectURIs           []string        `json:"redirectUris"`
	PostLogoutRedirectURIs []string        `json:"postLogoutRedirectUris"`
	ResponseTypes          []string        `json:"responseTypes"`
	GrantTypes             []string        `json:"grantTypes"`
	ApplicationType        string          `json:"applicationType"`
	AuthMethodType         string          `json:"authMethodType"`
	DevelopmentMode        bool            `json:"developmentMode"`
	LoginVersion           json.RawMessage `json:"loginVersion"`
}

func configuration(s settings) oidcConfiguration {
	return oidcConfiguration{
		RedirectURIs:           []string{s.redirectURI},
		PostLogoutRedirectURIs: []string{s.postLogoutURI},
		ResponseTypes:          []string{"OIDC_RESPONSE_TYPE_CODE"},
		GrantTypes:             []string{"OIDC_GRANT_TYPE_AUTHORIZATION_CODE"},
		ApplicationType:        "OIDC_APP_TYPE_WEB",
		AuthMethodType:         "OIDC_AUTH_METHOD_TYPE_BASIC",
		// Without it, Zitadel only accepts https redirect URIs.
		DevelopmentMode: true,
		// The login V2, at the address that Zitadel gives it by default, as in production.
		LoginVersion: json.RawMessage(`{"loginV2":{}}`),
	}
}

// registration is what Zitadel says of the application.
type registration struct {
	credentials

	RedirectURIs           []string `json:"redirectUris"`
	PostLogoutRedirectURIs []string `json:"postLogoutRedirectUris"`
	LoginVersion           struct {
		LoginV2 *struct{} `json:"loginV2"`
	} `json:"loginVersion"`
}

// application returns the existing application, without its secret.
func (r *registry) application(ctx context.Context, id string) (registration, error) {
	var existing struct {
		Application struct {
			OIDCConfiguration registration `json:"oidcConfiguration"`
		} `json:"application"`
	}
	err := r.api.Post(ctx, applications+"GetApplication", map[string]any{"applicationId": id}, &existing)
	if err != nil {
		return registration{}, fmt.Errorf("read the application: %w", err)
	}
	return existing.Application.OIDCConfiguration, nil
}

func (r *registry) createApplication(ctx context.Context, s settings) (registration, error) {
	var created struct {
		OIDCConfiguration registration `json:"oidcConfiguration"`
	}
	err := r.api.Post(ctx, applications+"CreateApplication", map[string]any{
		"projectId":         s.projectID,
		"applicationId":     s.applicationID,
		"name":              s.applicationName,
		"oidcConfiguration": configuration(s),
	}, &created)
	if err != nil {
		return registration{}, fmt.Errorf("create the application: %w", err)
	}
	return created.OIDCConfiguration, nil
}

// renewApplication brings the application up to date, and returns its new secret.
func (r *registry) renewApplication(ctx context.Context, s settings, existing registration) (string, error) {
	wanted := configuration(s)
	// Zitadel refuses an update that changes nothing.
	if !slices.Equal(existing.RedirectURIs, wanted.RedirectURIs) ||
		!slices.Equal(existing.PostLogoutRedirectURIs, wanted.PostLogoutRedirectURIs) ||
		existing.LoginVersion.LoginV2 == nil {
		err := r.api.Post(ctx, applications+"UpdateApplication", map[string]any{
			"projectId":     s.projectID,
			"applicationId": s.applicationID,
			"oidcConfiguration": map[string]any{
				"redirectUris":           wanted.RedirectURIs,
				"postLogoutRedirectUris": wanted.PostLogoutRedirectURIs,
				"loginVersion":           wanted.LoginVersion,
			},
		}, nil)
		if err != nil {
			return "", fmt.Errorf("update the application: %w", err)
		}
	}

	var generated credentials
	err := r.api.Post(ctx, applications+"GenerateClientSecret", map[string]any{
		"projectId":     s.projectID,
		"applicationId": s.applicationID,
	}, &generated)
	if err != nil {
		return "", fmt.Errorf("generate a client secret: %w", err)
	}
	return generated.ClientSecret, nil
}

func writeCredentials(path string, found credentials) error {
	if found.ClientID == "" || found.ClientSecret == "" {
		return errors.New("no client id or no client secret in the answers of Zitadel")
	}
	content, err := json.Marshal(found) //nolint:gosec // the file exists to hand the secret to the host
	if err != nil {
		return fmt.Errorf("write the credentials: %w", err)
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("write the credentials: %w", err)
	}
	if err = os.WriteFile(path, content, 0o600); err != nil {
		return fmt.Errorf("write the credentials: %w", err)
	}
	return nil
}
