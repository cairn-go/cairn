package hosting

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strconv"

	"github.com/cairn-go/cairn/modules/account"
	"github.com/cairn-go/cairn/validation"
)

// Settings are the environment variables of a host that serves. An application reads its
// own there, when it builds its modules:
//
//	key, err := services.Settings.Require("PAYMENT_KEY")
//
// The zero value is for a host that does not serve, but migrates its database or writes
// the documents of its modules: every setting is empty there, and none is required.
type Settings struct {
	lookup func(name string) string
}

// NewSettings returns the settings that lookup finds by their names, such as [os.Getenv].
// It returns an empty text for one that is not set.
func NewSettings(lookup func(name string) string) Settings { return Settings{lookup: lookup} }

// Get returns a setting, empty when it is not set.
func (s Settings) Get(name string) string {
	if s.lookup == nil {
		return ""
	}
	return s.lookup(name)
}

// Require returns a setting, and an error that names it when it is not set. An error about
// its value is the caller's to write: it must not quote a secret.
func (s Settings) Require(name string) (string, error) {
	value := s.Get(name)
	if value == "" && s.lookup != nil {
		return "", fmt.Errorf("%s is not set", name)
	}
	return value, nil
}

// requireAddress is Require for the address of an HTTP server.
func (s Settings) requireAddress(name string) (string, error) {
	value, err := s.Require(name)
	if err != nil || value == "" {
		return "", err
	}
	if address, err := url.Parse(value); err != nil || (address.Scheme != "http" && address.Scheme != "https") || address.Host == "" {
		return "", fmt.Errorf("%s is not an address that begins with http:// or https://", name)
	}
	return value, nil
}

// readDatabase reads what a host needs to migrate.
func readDatabase(settings Settings) (Config, error) {
	address, err := settings.Require("DATABASE_URL")
	return Config{DatabaseURL: address, Commit: settings.Get("COMMIT")}, err
}

// readServing reads what a host needs to serve, whatever its application.
func readServing(settings Settings) (Config, error) {
	config, err := readDatabase(settings)
	if err != nil {
		return Config{}, err
	}
	if value := settings.Get("MIGRATE_AT_STARTUP"); value != "" {
		if config.MigrateAtStartup, err = strconv.ParseBool(value); err != nil {
			return Config{}, errors.New("MIGRATE_AT_STARTUP is neither true nor false")
		}
	}
	if config.SignIn, err = readSignIn(settings); err != nil {
		return Config{}, err
	}
	config.Pages = settings.Get("PAGES")
	config.Settings = settings
	return config, nil
}

func readSignIn(settings Settings) (account.SignInConfig, error) {
	var config account.SignInConfig
	var err error
	if config.PublicURL, err = settings.requireAddress("PUBLIC_URL"); err != nil {
		return account.SignInConfig{}, err
	}
	if public, err := url.Parse(config.PublicURL); err != nil || public.Scheme+"://"+public.Host != config.PublicURL {
		return account.SignInConfig{}, errors.New("PUBLIC_URL is not a scheme and a host alone, such as https://app.example.com")
	}
	if config.Issuer, err = settings.requireAddress("OIDC_ISSUER"); err != nil {
		return account.SignInConfig{}, err
	}
	if config.ClientID, config.ClientSecret, err = readClient(settings); err != nil {
		return account.SignInConfig{}, err
	}
	if email := settings.Get("FIRST_ADMIN_EMAIL"); email != "" {
		if config.FirstAdminEmail, err = validation.Email(email, "FIRST_ADMIN_EMAIL", maxEmailLength); err != nil {
			return account.SignInConfig{}, err
		}
	}
	return config, nil
}

// maxEmailLength is that of the users of identity.
const maxEmailLength = 256

// readClient reads what the identity provider knows the application by, from a file that
// zitadelapp writes, or whoever deploys.
func readClient(settings Settings) (id, secret string, err error) {
	path, err := settings.Require("OIDC_CLIENT_FILE")
	if err != nil {
		return "", "", err
	}
	content, err := os.ReadFile(path) //nolint:gosec // whoever starts the host chooses the file
	if err != nil {
		// Without the path: somebody may have given the content of the file in its place.
		if failure, ok := errors.AsType[*fs.PathError](err); ok {
			err = failure.Err
		}
		return "", "", fmt.Errorf("read the file of OIDC_CLIENT_FILE: %w", err)
	}
	var client struct {
		ID     string `json:"clientId"`
		Secret string `json:"clientSecret"`
	}
	// The error of a parser may quote the secret.
	if json.Unmarshal(content, &client) != nil || client.ID == "" || client.Secret == "" {
		return "", "", errors.New("the file of OIDC_CLIENT_FILE has no clientId and clientSecret in JSON")
	}
	return client.ID, client.Secret, nil
}

// readPort returns the port to listen on.
func readPort(settings Settings) (string, error) {
	port := settings.Get("PORT")
	if port == "" {
		return defaultPort, nil
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return "", errors.New("PORT is not the number of a port")
	}
	return port, nil
}
