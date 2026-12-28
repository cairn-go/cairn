// Command zitadelapp registers an application in a Zitadel for development, as an OpenID
// Connect application, and writes its credentials to a file that its host reads. It is
// run at every start of the local environment:
//
//	go tool zitadelapp
//
// Its environment says everything:
//
//   - ZITADEL_URL, the address of Zitadel as browsers see it;
//   - ZITADEL_SYSTEM_USER and ZITADEL_SYSTEM_USER_KEY, a system user that Zitadel's
//     configuration declares, and its private key in PEM;
//   - ZITADEL_PROJECT_ID and ZITADEL_APPLICATION_ID, the identifiers that the application
//     chooses. Registering again with the same ones finds the same application;
//   - ZITADEL_PROJECT_NAME and ZITADEL_APPLICATION_NAME, what Zitadel's console shows;
//   - OIDC_REDIRECT_URI and OIDC_POST_LOGOUT_REDIRECT_URI, where Zitadel sends the
//     browser back after a sign-in and a sign-out;
//   - OIDC_CLIENT_FILE, the file to write.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/cairn-go/cairn/tools/zitadel"
)

func main() {
	if err := run(); err != nil {
		slog.Error("the application is not registered in Zitadel", "error", err)
		os.Exit(1)
	}
	slog.Info("the application is registered in Zitadel")
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s, err := readSettings(os.Getenv)
	if err != nil {
		return err
	}
	return register(ctx, s)
}

// required are the variables of the environment, none of which may be missing.
var required = []string{
	"ZITADEL_URL", "ZITADEL_SYSTEM_USER",
	"ZITADEL_PROJECT_ID", "ZITADEL_PROJECT_NAME", "ZITADEL_APPLICATION_ID", "ZITADEL_APPLICATION_NAME",
	"OIDC_REDIRECT_URI", "OIDC_POST_LOGOUT_REDIRECT_URI", "OIDC_CLIENT_FILE",
	"ZITADEL_SYSTEM_USER_KEY",
}

// readSettings reads the settings from the environment.
func readSettings(getenv func(name string) string) (settings, error) {
	var missing []string
	for _, name := range required {
		if getenv(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return settings{}, fmt.Errorf("missing from the environment: %s", strings.Join(missing, ", "))
	}
	config, err := zitadel.ReadConfig(getenv)
	if err != nil {
		return settings{}, err
	}
	return settings{
		zitadel:         config,
		projectID:       getenv("ZITADEL_PROJECT_ID"),
		projectName:     getenv("ZITADEL_PROJECT_NAME"),
		applicationID:   getenv("ZITADEL_APPLICATION_ID"),
		applicationName: getenv("ZITADEL_APPLICATION_NAME"),
		redirectURI:     getenv("OIDC_REDIRECT_URI"),
		postLogoutURI:   getenv("OIDC_POST_LOGOUT_REDIRECT_URI"),
		clientFile:      getenv("OIDC_CLIENT_FILE"),
	}, nil
}
