package entcore_test

import (
	"database/sql"
	"os"
	"testing"

	"github.com/cairn-go/cairn/testkit"
)

var postgres testkit.Postgres

func TestMain(m *testing.M) { os.Exit(postgres.Run(m)) }

// newDatabase returns an empty database of the test's own.
func newDatabase(t *testing.T) *sql.DB {
	t.Helper()
	return testkit.Open(t, postgres.NewDatabase(t))
}
