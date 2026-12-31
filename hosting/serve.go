package hosting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

const (
	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 10 * time.Second
)

// Serve answers requests on listener until ctx is done, then lets the requests in
// progress end, for ten seconds at most. It closes listener.
func (h *Host) Serve(ctx context.Context, listener net.Listener) error {
	if h.config.MigrateAtStartup {
		if err := h.Migrate(ctx); err != nil {
			return errors.Join(err, listener.Close())
		}
	}
	server := &http.Server{Handler: h.handler, ReadHeaderTimeout: readHeaderTimeout}

	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()

	select {
	case err := <-served:
		return fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
	}

	// ctx is already done: the requests in progress get a deadline of their own.
	stopping, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(stopping); err != nil {
		return fmt.Errorf("stop the HTTP server: %w", err)
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP: %w", err)
	}
	return nil
}

// health answers that the host runs, and from which commit. It asks nothing of the
// database: starting the host again would not repair it.
func health(commit string) http.HandlerFunc {
	answer, err := json.Marshal(struct {
		Status string `json:"status"`
		Commit string `json:"commit,omitempty"`
	}{"healthy", commit})
	if err != nil {
		panic(err) // two strings always have a JSON form
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// A failed write means the caller has gone: there is nobody left to tell.
		_, _ = w.Write(answer)
	}
}
