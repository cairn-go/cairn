package hosting_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/hosting"
	"github.com/cairn-go/cairn/testkit"
)

func TestTheHealthCheckTellsTheCommitThatRuns(t *testing.T) {
	t.Parallel()
	const commit = "0a22071f3c5de0f9a1b2c3d4e5f60718293a4b5c"
	for commit, want := range map[string]string{
		commit: `{"status":"healthy","commit":"` + commit + `"}`,
		"":     `{"status":"healthy"}`,
	} {
		host := newHost(t, application(), hosting.Config{DatabaseURL: noDatabase, Commit: commit})
		answer := call(t, host, http.MethodGet, "/health", nil, nil)
		if got := answer.Body.String(); answer.Code != http.StatusOK || got != want {
			t.Errorf("the health check answered %d %q, want 200 %q", answer.Code, got, want)
		}
	}
}

func TestServeStopsOnceTheRequestsInProgressHaveEnded(t *testing.T) {
	t.Parallel()
	arrived, finish := make(chan struct{}), make(chan struct{})
	slow := descriptor{Name: "slow", Routes: func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "get", Method: http.MethodGet, Path: ""},
			func(context.Context, *struct{}) (*struct{}, error) {
				close(arrived)
				<-finish
				return nil, nil
			})
	}}
	host := newHost(t, application(slow), hosting.Config{DatabaseURL: noDatabase})
	address, stop, served := start(t, host)
	answered := make(chan int, 1)
	go func() {
		status, _, err := get(t.Context(), "http://"+address+"/api/slow")
		if err != nil {
			t.Errorf("the request in progress failed: %v", err)
		}
		answered <- status
	}()
	<-arrived
	stop()

	// Once it refuses new connections, it is stopping.
	for deadline := time.Now().Add(5 * time.Second); ; {
		if _, _, err := get(t.Context(), "http://"+address+"/health"); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the host still takes requests")
		}
	}
	select {
	case err := <-served:
		t.Fatalf("Serve returned %v before the end of the request", err)
	default:
	}
	close(finish)
	if status := <-answered; status != http.StatusNoContent {
		t.Errorf("the request in progress answered %d, want 204", status)
	}
	wantStopped(t, served)
}

func TestServeMigratesFirstOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	// Each table begins with the name of its module.
	const prefixes = "SELECT DISTINCT split_part(tablename, '_', 1) AS prefix FROM pg_tables WHERE schemaname = 'public' ORDER BY prefix"
	for _, test := range []struct {
		name    string
		migrate bool
		want    []string
	}{
		{"asked", true, []string{"books", "cairn", "identity", "loans", "permission", "session"}},
		{"not asked", false, []string{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			url := postgres.NewDatabase(t)
			host := newHost(t, library, hosting.Config{DatabaseURL: url, MigrateAtStartup: test.migrate})
			address, stop, served := start(t, host)
			if status, _, err := get(t.Context(), "http://"+address+"/health"); err != nil || status != http.StatusOK {
				t.Errorf("the health check answered %d, %v", status, err)
			}
			if got := column(t, testkit.Open(t, url), prefixes); !cmp.Equal(got, test.want) {
				t.Errorf("the tables begin with %q, want %q", got, test.want)
			}
			stop()
			wantStopped(t, served)
		})
	}
}

func TestServeStopsWhenItCannotMigrate(t *testing.T) {
	t.Parallel()
	host := newHost(t, library, hosting.Config{DatabaseURL: noDatabase, MigrateAtStartup: true})
	listener := listen(t)
	if err := host.Serve(t.Context(), listener); err == nil {
		t.Error("Serve returned no error")
	}
	if _, err := listener.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Errorf("the listener is still open: %v", err)
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	return listener
}

// start serves host at address until stop. What Serve returns is sent to served.
func start(t *testing.T, host *hosting.Host) (address string, stop func(), served <-chan error) {
	t.Helper()
	listener := listen(t)
	ctx, cancel := context.WithCancel(t.Context())
	returned := make(chan error, 1)
	go func() { returned <- host.Serve(ctx, listener) }()
	return listener.Addr().String(), cancel, returned
}

func wantStopped(t *testing.T, served <-chan error) {
	t.Helper()
	select {
	case err := <-served:
		if err != nil {
			t.Errorf("the host stopped with an error: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Error("the host did not stop")
	}
}

// get asks on a connection of its own.
func get(ctx context.Context, address string) (status int, body string, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return 0, "", err
	}
	client := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	response, err := client.Do(request)
	if err != nil {
		return 0, "", err
	}
	content, err := io.ReadAll(response.Body)
	return response.StatusCode, string(content), errors.Join(err, response.Body.Close())
}
