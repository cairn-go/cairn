// Command shop is the shop's host. "shop migrate" brings its database up to date, and
// "shop" serves. Its environment:
//
//   - DATABASE_URL, a PostgreSQL;
//   - ADDRESS, where it listens, and PUBLIC_URL, its address for browsers;
//   - PAGES, the folder of the app, as Vite builds it;
//   - OIDC_ISSUER, and OIDC_CLIENT_FILE, which zitadelapp writes;
//   - FIRST_ADMIN_EMAIL, who gets the role admin.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/modules/account"

	"example.test/shop/host"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("the shop stopped", "error", err)
		os.Exit(1)
	}
}

func run(args []string) (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	migrate := len(args) == 1 && args[0] == "migrate"
	var signIn account.SignInConfig
	if !migrate {
		if signIn, err = readSignIn(); err != nil {
			return err
		}
	}
	db, err := entcore.Open(os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	shop, err := host.New(db, signIn, os.DirFS(os.Getenv("PAGES")), slog.Default())
	if err != nil {
		return err
	}
	if migrate {
		return shop.Migrate(ctx)
	}

	server := &http.Server{Addr: os.Getenv("ADDRESS"), Handler: shop.Handler(), ReadHeaderTimeout: 5 * time.Second}
	served := make(chan error, 1)
	go func() { served <- server.ListenAndServe() }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	stopping, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return server.Shutdown(stopping)
}

func readSignIn() (account.SignInConfig, error) {
	content, err := os.ReadFile(os.Getenv("OIDC_CLIENT_FILE"))
	if err != nil {
		return account.SignInConfig{}, err
	}
	var client struct{ ClientID, ClientSecret string }
	if err := json.Unmarshal(content, &client); err != nil {
		return account.SignInConfig{}, errors.New("OIDC_CLIENT_FILE is not what zitadelapp writes")
	}
	return account.SignInConfig{
		PublicURL: os.Getenv("PUBLIC_URL"), Issuer: os.Getenv("OIDC_ISSUER"), FirstAdminEmail: os.Getenv("FIRST_ADMIN_EMAIL"),
		ClientID: client.ClientID, ClientSecret: client.ClientSecret,
	}, nil
}
