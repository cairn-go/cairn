package hosting

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/web/openapi"
)

const defaultPort = "8080"

// Main is the whole command of an application, whose settings are its environment
// variables. Without argument, it serves until it is interrupted. "migrate" applies the
// migrations to the database, runs the seeders and ends: a deployment runs it before it
// starts the new version.
//
//   - DATABASE_URL, the PostgreSQL database. "migrate" needs nothing else.
//   - PORT, where it listens, 8080 by default.
//   - PUBLIC_URL, the address of the application for browsers, without a path.
//   - OIDC_ISSUER, the address of the identity provider, and OIDC_CLIENT_FILE, a file with
//     the clientId and the clientSecret that it knows the application by, in JSON. It is
//     read once, at start-up.
//   - FIRST_ADMIN_EMAIL, who gets the role admin at their first sign-in. Optional.
//   - PAGES, the folder of the app, as Vite builds it, to serve its pages beside the API. It
//     is read once, at start-up. Optional: in development, Vite serves them.
//   - MIGRATE_AT_STARTUP, true to migrate each time it starts, in development. Optional.
//   - COMMIT, the hash of the commit that it was built from, which the health check and the
//     log tell. Optional.
//
// An application whose modules ask for [Services.Blobs] or [Services.Emails] also has their
// settings, and those that it reads from [Services.Settings].
func Main(app Application) {
	if err := runMain(app); err != nil {
		slog.Error("the host stopped", "error", err)
		os.Exit(1)
	}
}

func runMain(app Application) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return Run(ctx, app, os.Args[1:], os.Getenv)
}

// Run is [Main] with its arguments and its environment, until ctx is done. An error about
// a setting names it, and does not quote it.
func Run(ctx context.Context, app Application, args []string, getenv func(name string) string) (err error) {
	settings := NewSettings(getenv)
	switch {
	case len(args) == 0:
		return serve(ctx, app, settings)
	case len(args) == 1 && args[0] == "migrate":
		return migrate(ctx, app, settings)
	default:
		return fmt.Errorf("unknown arguments %q: give none to serve, or migrate", args)
	}
}

func migrate(ctx context.Context, app Application, settings Settings) (err error) {
	config, err := readDatabase(settings)
	if err != nil {
		return err
	}
	config.Logger = slog.Default()
	host, err := New(app, config)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, host.Close()) }()
	return host.Migrate(ctx)
}

func serve(ctx context.Context, app Application, settings Settings) (err error) {
	config, err := readServing(settings)
	if err != nil {
		return err
	}
	port, err := readPort(settings)
	if err != nil {
		return err
	}
	config.Logger = slog.Default()
	host, err := New(app, config)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, host.Close()) }()

	var listen net.ListenConfig
	listener, err := listen.Listen(ctx, "tcp", net.JoinHostPort("", port))
	if err != nil {
		return fmt.Errorf("listen on PORT: %w", err)
	}
	config.Logger.InfoContext(ctx, "the host is listening", "address", listener.Addr().String(), "commit", config.Commit)
	return host.Serve(ctx, listener)
}

// WriteDocuments writes the OpenAPI document of modules of app, or of Cairn, each into the
// folder of its React package, such as "modules/orders/ui": see [openapi.WriteDocuments].
// No service has to run, and no setting is read. An application has a small command for it,
// apart from the one that it delivers.
func WriteDocuments(app Application, folders ...string) error {
	// The modules only keep the database: using it would panic.
	_, modules, err := build(app, Config{Logger: slog.Default()}, new(sql.DB), events.NewBus())
	if err != nil {
		return err
	}
	return openapi.WriteDocuments(folders, modules...)
}
