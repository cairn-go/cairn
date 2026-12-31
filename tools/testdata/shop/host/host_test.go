package host_test

import (
	"log/slog"
	"net/http"
	"os"
	"testing"
	"uuid"

	"github.com/cairn-go/cairn/hosting"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/testkit"

	"example.test/shop/host"
)

var postgres testkit.Postgres

func TestMain(m *testing.M) { os.Exit(postgres.Run(m)) }

func TestTheShopChecksThePermissionsOfItsModules(t *testing.T) {
	t.Parallel()
	shop, err := hosting.NewForTest(host.Application(),
		hosting.Config{DatabaseURL: postgres.NewDatabase(t), Logger: slog.New(slog.DiscardHandler)}, testkit.Authenticator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := shop.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := shop.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	client := testkit.NewClient(shop.Handler()).As(security.User{ID: uuid.NewV7(), Name: "Bob"})
	client.Do(t, http.MethodGet, "/api/greetings", nil).Want(t, http.StatusOK, nil)
	client.Do(t, http.MethodGet, "/api/orders", nil).WantProblem(t, http.StatusForbidden, "Authorization:PermissionNotGranted")
}
