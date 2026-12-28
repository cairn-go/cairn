package orders_test

import (
	"net/http"
	"os"
	"testing"
	"uuid"

	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/security"
	"github.com/cairn-go/cairn/testkit"

	"example.test/shop/modules/orders"
)

const path = "/api/orders"

var postgres testkit.Postgres

func TestMain(m *testing.M) { os.Exit(postgres.Run(m)) }

func newHost(t *testing.T) *testkit.Host {
	t.Helper()
	return testkit.NewHost(t, &postgres, func(services testkit.Services) ([]module.Module, error) {
		m, err := orders.New(orders.Config{DB: services.DB, UnitOfWork: services.UnitOfWork, Checker: services.Checker})
		return []module.Module{m}, err
	})
}

func TestAnOrderIsListedOncePlaced(t *testing.T) {
	t.Parallel()
	client := newHost(t).As(security.User{ID: uuid.NewV7(), Name: "Ada"})
	client.Do(t, http.MethodPost, path, map[string]string{"reference": "A-1"}).Want(t, http.StatusCreated, nil)

	var list struct {
		Items []struct{ Reference string }
	}
	client.Do(t, http.MethodGet, path, nil).Want(t, http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Reference != "A-1" {
		t.Errorf("the orders are %+v, want A-1", list.Items)
	}
}

func TestOrdersAreNotForAnonymousCallers(t *testing.T) {
	t.Parallel()
	newHost(t).Do(t, http.MethodGet, path, nil).WantProblem(t, http.StatusUnauthorized, security.CodeUnauthenticated)
}
