// Package account is the module by which users sign in and out through the identity
// provider, and by which the front end knows the current user. It is the counterpart
// of ABP's Account module.
package account

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"

	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/modules/account/internal/application"
	"github.com/cairn-go/cairn/modules/account/internal/httpapi"
	identity "github.com/cairn-go/cairn/modules/identity/contracts"
	permissions "github.com/cairn-go/cairn/modules/permission-management/contracts"
	"github.com/cairn-go/cairn/session"
	"github.com/cairn-go/cairn/uow"
)

// Config holds what the module needs and its options.
type Config struct {
	UnitOfWork *uow.Runner
	// Users and Permissions are those of identity and permission-management, which
	// the host lists before this module.
	Users       identity.UserIntegrationService
	Permissions permissions.PermissionIntegrationService
	Sessions    *session.Store
	Logger      *slog.Logger
	// SignIn may be left empty by a host that serves nothing, to migrate its database
	// or to write its OpenAPI document. Nobody can sign in then.
	SignIn SignInConfig
}

// SignInConfig says how users sign in.
type SignInConfig struct {
	// PublicURL is the address of the application for browsers, without a path, such
	// as "https://app.example.com". The identity provider sends users back to
	// /auth/callback there, and to / after they sign out.
	PublicURL string
	// Issuer is the address of the identity provider.
	Issuer string
	// ClientID and ClientSecret are what it knows the application by.
	ClientID     string
	ClientSecret string
	// FirstAdminEmail is the email of the account that gets the role admin at its
	// first sign-in, whatever its case. Empty, nobody does.
	FirstAdminEmail string
}

// check refuses a configuration that is neither complete nor empty.
func (c SignInConfig) check() error {
	if c == (SignInConfig{FirstAdminEmail: c.FirstAdminEmail}) {
		return nil
	}
	if c.PublicURL == "" || c.Issuer == "" || c.ClientID == "" || c.ClientSecret == "" {
		return errors.New("to sign in, PublicURL, Issuer, ClientID and ClientSecret are all required")
	}
	public, err := url.Parse(c.PublicURL)
	if err != nil {
		return fmt.Errorf("PublicURL: %w", err)
	}
	if public.Scheme != "http" && public.Scheme != "https" || public.Host == "" || public.Scheme+"://"+public.Host != c.PublicURL {
		return fmt.Errorf("PublicURL %q is not a scheme and a host alone", c.PublicURL)
	}
	return nil
}

// Module is the module descriptor.
type Module struct {
	currentUser *application.CurrentUserAppService
	browser     *httpapi.Browser
}

// New wires the module's layers. It does no I/O: the identity provider is only asked
// for its configuration when the first user signs in.
func New(config Config) (*Module, error) {
	if config.UnitOfWork == nil || config.Users == nil || config.Permissions == nil || config.Sessions == nil || config.Logger == nil {
		return nil, errors.New("account: UnitOfWork, Users, Permissions, Sessions and Logger are required")
	}
	if err := config.SignIn.check(); err != nil {
		return nil, fmt.Errorf("account: %w", err)
	}
	accounts, err := application.NewAccountAppService(config.Users, config.UnitOfWork, config.SignIn.FirstAdminEmail)
	if err != nil {
		return nil, fmt.Errorf("account: %w", err)
	}
	return &Module{
		currentUser: application.NewCurrentUserAppService(config.Permissions),
		browser: httpapi.NewBrowser(accounts, config.Sessions, httpapi.ProviderConfig{
			PublicURL: config.SignIn.PublicURL, Issuer: config.SignIn.Issuer,
			ClientID: config.SignIn.ClientID, ClientSecret: config.SignIn.ClientSecret,
		}, config.Logger),
	}, nil
}

// Descriptor declares the module to the host.
func (m *Module) Descriptor() module.Descriptor {
	return module.Descriptor{Name: "account", Routes: httpapi.Routes(m.currentUser), Handlers: m.browser.Register}
}
