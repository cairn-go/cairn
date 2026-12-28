package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// application is a copy of the sample one, that installs Cairn from a [source].
type application struct {
	ctx         context.Context //nolint:containedctx // the trial is one long operation
	dir         string
	version     string
	environment []string
}

// newApplication copies the sample application of repository to dir, and gives its
// packages the versions that Cairn is tried with.
func newApplication(ctx context.Context, repository, dir, version string, from source) (*application, error) {
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(repository, filepath.FromSlash(sample)))); err != nil {
		return nil, fmt.Errorf("copy the sample application: %w", err)
	}
	app := &application{ctx: ctx, dir: dir, version: version, environment: isolated(from.environment...)}
	if from.npmrc != "" {
		if err := app.write(".npmrc", from.npmrc); err != nil {
			return nil, err
		}
	}
	if err := app.writeCatalog(repository); err != nil {
		return nil, err
	}
	return app, nil
}

// writeCatalog fills the catalog of the application, by which its packages name their
// versions, with those of Cairn's own workspace, and with the version of Cairn to try.
func (a *application) writeCatalog(repository string) error {
	var workspace struct{ Catalog, DevDependencies map[string]string }
	content, err := os.ReadFile(filepath.Join(repository, "package.json")) //nolint:gosec // the root of the repository
	if err != nil {
		return err
	}
	if err := json.Unmarshal(content, &workspace); err != nil {
		return fmt.Errorf("read package.json: %w", err)
	}
	catalog := map[string]string{}
	for name, version := range workspace.DevDependencies {
		if !strings.Contains(version, ":") {
			catalog[name] = version
		}
	}
	for name, version := range workspace.Catalog {
		catalog[name] = version
	}
	for _, name := range []string{"account", "client", "clientgen", "frontlint", "identity", "module", "permission-management", "shell", "testkit", "ui"} {
		catalog["@cairn-go/"+name] = a.version
	}

	var manifest map[string]any
	content, err = os.ReadFile(filepath.Join(a.dir, "package.json"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(content, &manifest); err != nil {
		return fmt.Errorf("read the application's package.json: %w", err)
	}
	manifest["catalog"] = catalog
	content, err = json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return a.write("package.json", string(content))
}

// try does what a developer does with Cairn, from its installation to a page in a browser.
func (a *application) try() error {
	depcheck := []string{"go", "tool", "depcheck", "-framework", cairn, "-modules", "modules", "-host", "host", "-tools", "tools"}
	lint := []string{"bun", "run", "lint"}
	for _, step := range []func() error{
		a.runs("go", "mod", "init", "example.test/shop"),
		// Of all its packages: the tools read those that a module uses, before "go mod tidy"
		// can find the generated ones.
		a.runs("go", "get", cairn+"/...@v"+a.version),
		a.runs("go", "get", "-tool", cairn+"/tools/entgen", cairn+"/tools/depcheck", cairn+"/tools/zitadelapp"),
		a.runs("bun", "install"),

		a.runs("go", "tool", "entgen", "-name", "init", "modules/*"),
		a.runs("go", "mod", "tidy"),
		a.runs("go", "tool", "entgen", "-check", "modules/*"),
		a.runs("go", "run", "./host/cmd/openapi", "modules/orders/ui"),
		a.runs("bun", "run", "generate"),

		a.runs("go", "vet", "./..."),
		a.runs("go", "test", "./..."),
		a.runs("bun", "run", "typecheck"),
		a.runs("bun", "run", "test"),

		a.runs(depcheck...),
		a.refuses("modules/orders/internal/domain/clock.go", "package domain\n\nimport _ \""+cairn+"/entcore\"\n",
			"modules/orders/internal/domain imports "+cairn+"/entcore", depcheck...),
		a.runs(lint...),
		a.refuses("modules/orders/ui/src/internal/users.ts", "export { menu } from \"@cairn-go/identity\";\n",
			"A module or a shared package only imports shared packages", lint...),

		a.runs("bun", "run", "build"),
		a.runs("go", "build", "-o", "shop", "./host/cmd/shop"),
		a.serves,
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// runs is the step of a command that must succeed.
func (a *application) runs(command ...string) func() error { return a.runsWith(nil, command...) }

// runsWith is runs with more environment variables.
func (a *application) runsWith(variables []string, command ...string) func() error {
	return func() error {
		fmt.Println("\ntrial: " + strings.Join(command, " "))
		started := a.command(variables, command...)
		started.Stdout, started.Stderr = os.Stdout, os.Stderr
		if err := started.Run(); err != nil {
			return fmt.Errorf("%s: %w", strings.Join(command, " "), err)
		}
		return nil
	}
}

// refuses is the step of a check that must find what is wrong with a file, which is there
// only for this step, and say it with these words.
func (a *application) refuses(file, content, words string, command ...string) func() error {
	return func() (err error) {
		fmt.Printf("\ntrial: %s, which must refuse %s\n", strings.Join(command, " "), file)
		if err := a.write(file, content); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, os.Remove(filepath.Join(a.dir, filepath.FromSlash(file)))) }()
		out, failure := a.command(nil, command...).CombinedOutput()
		if failure == nil || !strings.Contains(string(out), words) {
			return fmt.Errorf("%s did not say %q of %s, but (%v):\n%s", strings.Join(command, " "), words, file, failure, out) //nolint:errorlint // no caller looks for it, and it may be nil
		}
		return nil
	}
}

// serves registers the application, starts it on a database of its own, asks it something,
// and opens it in a browser.
func (a *application) serves() (err error) {
	provider, err := startZitadel()
	if err != nil {
		return err
	}
	defer provider.Close()
	key, err := provider.systemUserKey()
	if err != nil {
		return err
	}
	fmt.Println("\ntrial: start a PostgreSQL")
	database, stopDatabase, err := startDatabase(a.ctx)
	if err != nil {
		return fmt.Errorf("start PostgreSQL: %w", err)
	}
	defer func() { err = errors.Join(err, stopDatabase()) }()
	address, err := a.freeAddress()
	if err != nil {
		return err
	}
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	// Browsers take localhost for a safe place, as HTTPS, which the cookies need.
	public := "http://localhost:" + port
	clientFile := filepath.Join(a.dir, "client.json")
	const name = "The shop"
	settings := []string{
		"DATABASE_URL=" + database, "ADDRESS=" + address, "PUBLIC_URL=" + public, "PAGES=" + filepath.Join(a.dir, "app", "dist"),
		"OIDC_ISSUER=" + provider.URL, "OIDC_CLIENT_FILE=" + clientFile, "FIRST_ADMIN_EMAIL=" + administrator,
	}

	err = a.runsWith([]string{
		"ZITADEL_URL=" + provider.URL, "ZITADEL_SYSTEM_USER=tool", "ZITADEL_SYSTEM_USER_KEY=" + key,
		"ZITADEL_PROJECT_ID=shop", "ZITADEL_PROJECT_NAME=" + name, "ZITADEL_APPLICATION_ID=shop-host", "ZITADEL_APPLICATION_NAME=" + name,
		"OIDC_REDIRECT_URI=" + public + "/auth/callback", "OIDC_POST_LOGOUT_REDIRECT_URI=" + public + "/", "OIDC_CLIENT_FILE=" + clientFile,
	}, "go", "tool", "zitadelapp")()
	if err != nil {
		return err
	}
	if got := provider.registered(); got != name {
		return fmt.Errorf("zitadelapp registered the application as %q, not %q", got, name)
	}
	if err := a.runsWith(settings, "./shop", "migrate")(); err != nil {
		return err
	}

	fmt.Println("\ntrial: ./shop")
	host := a.command(settings, "./shop")
	host.Stdout, host.Stderr = os.Stdout, os.Stderr
	if err := host.Start(); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, host.Process.Signal(syscall.SIGTERM), host.Wait()) }()
	if err := a.answers(public+"/api/greetings", "Welcome to the shop"); err != nil {
		return err
	}

	if err := a.runs("bun", "run", "--cwd", "e2e", "browser")(); err != nil {
		return err
	}
	return a.runsWith([]string{"SHOP_URL=" + public}, "bun", "run", "--cwd", "e2e", "test")()
}

// answers waits for the application to start, and checks what it answers at this address.
func (a *application) answers(address, want string) error {
	fmt.Println("\ntrial: GET " + address)
	var last error
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline) && a.ctx.Err() == nil; time.Sleep(200 * time.Millisecond) {
		body, err := a.get(address)
		if err == nil && strings.Contains(body, want) {
			return nil
		}
		last = errors.Join(err, fmt.Errorf("it answered %q, without %q", body, want))
	}
	return errors.Join(last, a.ctx.Err())
}

func (a *application) get(address string) (string, error) {
	request, err := http.NewRequestWithContext(a.ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return "", err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", err
	}
	body, err := io.ReadAll(response.Body)
	return string(body), errors.Join(err, response.Body.Close())
}

// freeAddress returns an address of this machine that nothing listens to.
func (a *application) freeAddress() (string, error) {
	var config net.ListenConfig
	listener, err := config.Listen(a.ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	return listener.Addr().String(), listener.Close()
}

func (a *application) command(variables []string, command ...string) *exec.Cmd {
	started := exec.CommandContext(a.ctx, command[0], command[1:]...) //nolint:gosec // the commands are written above
	started.Dir = a.dir
	started.Env = append(append([]string{}, a.environment...), variables...)
	// Interrupted, a command removes the containers that it started.
	started.Cancel = func() error { return started.Process.Signal(syscall.SIGTERM) }
	started.WaitDelay = 20 * time.Second
	return started
}

func (a *application) write(path, content string) error {
	return os.WriteFile(filepath.Join(a.dir, filepath.FromSlash(path)), []byte(content), 0o600)
}
