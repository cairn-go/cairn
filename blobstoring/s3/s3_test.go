package s3_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/blobstoring"
	"github.com/cairn-go/cairn/blobstoring/internal/containertest"
	"github.com/cairn-go/cairn/blobstoring/s3"
)

func TestContainer(t *testing.T) {
	config := startGarage(t)
	containertest.Run(t, func(t *testing.T, name string) blobstoring.Container {
		return newContainer(t, config, name)
	})

	// None of these may pass for a missing blob.
	t.Run("a wrong key is an error", func(t *testing.T) {
		wrong := config
		wrong.SecretAccessKey = strings.Repeat("1", 64)
		container := newContainer(t, wrong, "logos")

		if _, err := container.Get(t.Context(), "blob"); err == nil || errors.Is(err, blobstoring.ErrNotFound) {
			t.Errorf("Get: %v, want a refusal", err)
		}
		if _, err := container.Exists(t.Context(), "blob"); err == nil {
			t.Error("Exists succeeded, want an error")
		}
		if err := container.Save(t.Context(), "blob", nil); err == nil {
			t.Error("Save succeeded, want an error")
		}
		if err := container.Delete(t.Context(), "blob"); err == nil {
			t.Error("Delete succeeded, want an error")
		}
	})

	t.Run("a missing bucket is an error", func(t *testing.T) {
		wrong := config
		wrong.Bucket = "missing"
		container := newContainer(t, wrong, "logos")

		if _, err := container.Get(t.Context(), "blob"); err == nil || errors.Is(err, blobstoring.ErrNotFound) {
			t.Errorf("Get: %v, want an error about the bucket", err)
		}
		if err := container.Save(t.Context(), "blob", nil); err == nil {
			t.Error("Save succeeded, want an error")
		}
		if err := container.Delete(t.Context(), "blob"); err == nil {
			t.Error("Delete succeeded, want an error")
		}
	})
}

// Work after a commit calls the server without a deadline of its own.
func TestAServerThatDoesNotAnswerIsAnError(t *testing.T) {
	t.Parallel()
	ended := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-ended }))
	t.Cleanup(func() {
		close(ended)
		server.Close()
	})
	container := newContainer(t, s3.Config{
		Endpoint: server.URL, Region: "garage", Bucket: "bucket", AccessKeyID: "key", SecretAccessKey: "secret", Timeout: 20 * time.Millisecond,
	}, "logos")
	if err := container.Delete(t.Context(), "blob"); err == nil {
		t.Error("Delete succeeded, want an error")
	}
}

func TestRequestsHaveTheBucketInTheirPathAndNoOptionalChecksum(t *testing.T) {
	var paths, checksums []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		for header := range r.Header {
			if strings.Contains(strings.ToLower(header), "checksum") {
				checksums = append(checksums, header)
			}
		}
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	config := validConfig()
	config.Endpoint = server.URL

	if err := newContainer(t, config, "logos").Save(t.Context(), "2026/logo.png", []byte("content")); err != nil {
		t.Fatalf("Save: %v", err)
	}

	want := []string{"HEAD /bucket/logos/2026/logo.png", "PUT /bucket/logos/2026/logo.png"}
	if diff := cmp.Diff(want, paths); diff != "" {
		t.Errorf("requests (-want +got):\n%s", diff)
	}
	if len(checksums) > 0 {
		t.Errorf("the requests have the headers %v, which not every S3 server knows", checksums)
	}
}

func TestNewContainerRefusesAnIncompleteConfiguration(t *testing.T) {
	tests := map[string]func(*s3.Config){
		"no endpoint":                func(c *s3.Config) { c.Endpoint = "" },
		"an endpoint without scheme": func(c *s3.Config) { c.Endpoint = "localhost:3900" },
		"an endpoint without host":   func(c *s3.Config) { c.Endpoint = "http://" },
		"no region":                  func(c *s3.Config) { c.Region = "" },
		"no bucket":                  func(c *s3.Config) { c.Bucket = "" },
		"no access key":              func(c *s3.Config) { c.AccessKeyID = "" },
		"no secret":                  func(c *s3.Config) { c.SecretAccessKey = " " },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			config := validConfig()
			change(&config)
			if _, err := s3.NewContainer(config, "logos"); err == nil {
				t.Error("NewContainer succeeded, want an error")
			}
		})
	}
	t.Run("an invalid name", func(t *testing.T) {
		if _, err := s3.NewContainer(validConfig(), "books/covers"); err == nil {
			t.Error("NewContainer succeeded, want an error")
		}
	})
}

func validConfig() s3.Config {
	return s3.Config{
		Endpoint: "http://localhost:3900", Region: "garage", Bucket: "bucket", AccessKeyID: "key", SecretAccessKey: "secret",
	}
}

func newContainer(t *testing.T, config s3.Config, name string) *s3.Container {
	t.Helper()
	container, err := s3.NewContainer(config, name)
	if err != nil {
		t.Fatalf("NewContainer: %v", err)
	}
	return container
}
