package testkit

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // the "pgx" driver
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/cairn-go/cairn/entcore"
)

const postgresImage = "postgres:18.7"

// Postgres is the PostgreSQL server that the tests of a package share, in a
// container. It starts when a test first needs it, and stops after the last one.
// Its zero value is ready for TestMain:
//
//	var postgres testkit.Postgres
//
//	func TestMain(m *testing.M) { os.Exit(postgres.Run(m)) }
type Postgres struct {
	running   atomic.Bool
	start     sync.Once
	container testcontainers.Container
	address   string
	err       error
	databases atomic.Int64
}

// Run runs the tests, stops the server and returns the exit code.
func (p *Postgres) Run(m *testing.M) (code int) {
	p.running.Store(true)
	code = m.Run()
	if err := testcontainers.TerminateContainer(p.container); err != nil {
		fmt.Fprintln(os.Stderr, "testkit: stop PostgreSQL:", err)
		return max(code, 1)
	}
	return code
}

// NewDatabase returns the URL of an empty database, dropped when the test ends.
func (p *Postgres) NewDatabase(tb testing.TB) (url string) {
	tb.Helper()
	if !p.running.Load() {
		tb.Fatalf("testkit: the package needs a TestMain that calls Postgres.Run")
	}
	p.start.Do(p.run)
	if p.err != nil {
		tb.Fatalf("testkit: start PostgreSQL: %v", p.err)
	}
	server := Open(tb, databaseURL(p.address, "postgres"))
	name := fmt.Sprintf("test_%d", p.databases.Add(1))
	if _, err := server.ExecContext(tb.Context(), "CREATE DATABASE "+name); err != nil {
		tb.Fatalf("testkit: create a database: %v", err)
	}
	tb.Cleanup(func() {
		// The context of the test has just ended.
		if _, err := server.ExecContext(context.WithoutCancel(tb.Context()), "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			tb.Errorf("testkit: drop the database: %v", err)
		}
	})
	return databaseURL(p.address, name)
}

// Open returns the database at url, closed when the test ends.
func Open(tb testing.TB, url string) *sql.DB {
	tb.Helper()
	db, err := entcore.Open(url)
	if err != nil {
		tb.Fatalf("testkit: %v", err)
	}
	tb.Cleanup(func() {
		if err := db.Close(); err != nil {
			tb.Errorf("testkit: close the database: %v", err)
		}
	})
	return db
}

func (p *Postgres) run() {
	// The server outlives the test that starts it.
	ctx := context.Background()
	const port = "5432/tcp"
	url := func(host string, port network.Port) string {
		return databaseURL(host+":"+port.Port(), "postgres")
	}
	container, err := testcontainers.Run(ctx, postgresImage,
		testcontainers.WithEnv(map[string]string{"POSTGRES_PASSWORD": "postgres"}),
		testcontainers.WithExposedPorts(port),
		// Nothing has to survive a crash: databases are created faster.
		testcontainers.WithCmd("postgres", "-c", "fsync=off"),
		testcontainers.WithWaitStrategy(wait.ForSQL(port, "pgx", url)),
	)
	if container != nil {
		p.container = container // even when it failed, for Run to remove it
	}
	if err != nil {
		p.err = err
		return
	}
	p.address, p.err = container.PortEndpoint(ctx, port, "")
}

func databaseURL(address, name string) string {
	return "postgres://postgres:postgres@" + address + "/" + name
}
