package hosting_test

import (
	"compress/gzip"
	"context"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/hosting"
)

const (
	page   = "<!doctype html><title>Library</title>"
	script = "assets/index-DUqxkR3e.js"
)

// built returns a folder with what Vite builds of an app, and with files.
func built(t *testing.T, files map[string]string) string {
	t.Helper()
	folder := t.TempDir()
	for _, all := range []map[string]string{{
		"index.html": page,
		"icon.svg":   "<svg/>",
		script:       "start()",
	}, files} {
		for name, content := range all {
			path := filepath.Join(folder, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return folder
}

// Nothing here has a session, nor a database to look for one in: the pages need no user.
func TestAHostServesThePagesBesideTheAPI(t *testing.T) {
	t.Parallel()
	host := newHost(t, application(visitor), hosting.Config{DatabaseURL: noDatabase, Pages: built(t, nil)})
	for path, want := range map[string]struct {
		status int
		body   string
	}{
		"/":                          {http.StatusOK, page},
		"/admin/users?sort=name":     {http.StatusOK, page}, // the address of a page
		"/nowhere":                   {http.StatusOK, page}, // the app says that it does not exist
		"/authors":                   {http.StatusOK, page},
		"/assets":                    {status: http.StatusNotFound},
		"/icon.svg":                  {http.StatusOK, "<svg/>"},
		"/" + script:                 {http.StatusOK, "start()"},
		"/assets/index-of-before.js": {status: http.StatusNotFound},
		"/assets/":                   {status: http.StatusNotFound},
		"/api/nowhere":               {status: http.StatusNotFound},
		"/api/visitor/nowhere":       {status: http.StatusNotFound},
		"/auth":                      {status: http.StatusNotFound},
		"/auth/nowhere":              {status: http.StatusNotFound},
		"/auth/logout":               {status: http.StatusNotFound}, // a link does not sign out
		"/api/visitor":               {status: http.StatusUnauthorized},
		"/health":                    {http.StatusOK, `{"status":"healthy"}`},
	} {
		got := call(t, host, http.MethodGet, path, nil, nil)
		if got.Code != want.status || (want.body != "" && got.Body.String() != want.body) || (want.body == "" && strings.Contains(got.Body.String(), page)) {
			t.Errorf("%s answered %d %s, want %d %s", path, got.Code, got.Body, want.status, want.body)
		}
	}
	if got := call(t, host, http.MethodHead, "/admin/users", nil, nil); got.Code != http.StatusOK {
		t.Errorf("HEAD of a page answered %d", got.Code)
	}
	if got := call(t, host, http.MethodPost, "/admin/users", nil, nil); got.Code != http.StatusMethodNotAllowed || got.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST to a page answered %d %v", got.Code, got.Header())
	}
}

func TestWithoutAFolderAHostServesNoPage(t *testing.T) {
	t.Parallel()
	host := newHost(t, application(visitor), hosting.Config{DatabaseURL: noDatabase})
	for _, path := range []string{"/", "/admin/users", "/index.html"} {
		if got := call(t, host, http.MethodGet, path, nil, nil); got.Code != http.StatusNotFound {
			t.Errorf("%s answered %d %s, want 404", path, got.Code, got.Body)
		}
	}
}

// A new version has another page at the same address, and other names for its assets.
func TestBrowsersKeepTheAssetsAndAskAgainForThePage(t *testing.T) {
	t.Parallel()
	host := newHost(t, application(), hosting.Config{DatabaseURL: noDatabase, Pages: built(t, nil)})
	for path, want := range map[string]string{
		"/" + script:                 "public, max-age=31536000, immutable",
		"/":                          "no-cache",
		"/admin/users":               "no-cache",
		"/icon.svg":                  "no-cache",
		"/assets/index-of-before.js": "",
	} {
		if got := call(t, host, http.MethodGet, path, nil, nil).Header().Get("Cache-Control"); got != want {
			t.Errorf("%s has Cache-Control %q, want %q", path, got, want)
		}
	}
}

func TestAskingAgainForThePageOnlyAnswersANewOne(t *testing.T) {
	t.Parallel()
	folder := built(t, nil)
	before := newHost(t, application(), hosting.Config{DatabaseURL: noDatabase, Pages: folder})
	seen := http.Header{"If-None-Match": {call(t, before, http.MethodGet, "/", nil, nil).Header().Get("ETag")}}
	if got := call(t, before, http.MethodGet, "/admin/users", nil, seen); got.Code != http.StatusNotModified || got.Body.Len() > 0 {
		t.Errorf("the same page answered %d %s, want 304", got.Code, got.Body)
	}

	// The files of an image may all have the same date, whatever the version.
	path := filepath.Join(folder, "index.html")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("a new one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	after := newHost(t, application(), hosting.Config{DatabaseURL: noDatabase, Pages: folder})
	if got := call(t, after, http.MethodGet, "/", nil, seen); got.Code != http.StatusOK || got.Body.String() != "a new one" {
		t.Errorf("the page of a new version answered %d %s", got.Code, got.Body)
	}
}

func TestTextIsCompressedForTheBrowsersThatAcceptIt(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a line of text\n", 100)
	host := newHost(t, application(), hosting.Config{DatabaseURL: noDatabase, Pages: built(t, map[string]string{
		"index.html": long, script: long, "assets/index-B1x.css": long, "assets/data-C2y.json": long, "icon.svg": long,
		"assets/photo-D3z.png": long, "short.txt": "a",
	})})
	for name, test := range map[string]struct {
		path, accept     string
		compressed, vary bool
	}{
		"the page":              {"/admin/users", "gzip, deflate, br", true, true},
		"a script":              {"/" + script, "gzip", true, true},
		"a style sheet":         {"/assets/index-B1x.css", "br;q=1.0, GZIP;q=0.8", true, true},
		"data":                  {"/assets/data-C2y.json", "*", true, true},
		"a drawing":             {"/icon.svg", "gzip", true, true},
		"a picture":             {"/assets/photo-D3z.png", "gzip", false, false},
		"longer once done":      {"/short.txt", "gzip", false, false},
		"nothing accepted":      {"/" + script, "", false, true},
		"another one accepted":  {"/" + script, "br", false, true},
		"gzip refused":          {"/" + script, "gzip;q=0, *", false, true},
		"gzip refused, in long": {"/" + script, "br, gzip; q=0.000", false, true},
	} {
		got := call(t, host, http.MethodGet, test.path, nil, http.Header{"Accept-Encoding": {test.accept}})
		if compressed := got.Header().Get("Content-Encoding") == "gzip"; compressed != test.compressed {
			t.Errorf("%s: compressed is %v, want %v", name, compressed, test.compressed)
			continue
		}
		// Between the host and browsers, a cache keeps both forms apart.
		if vary := got.Header().Get("Vary") == "Accept-Encoding"; vary != test.vary {
			t.Errorf("%s has Vary %q", name, got.Header().Get("Vary"))
		}
		if !test.compressed {
			continue
		}
		reader, err := gzip.NewReader(got.Body)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if content, err := io.ReadAll(reader); err != nil || string(content) != long {
			t.Errorf("%s has another content once decompressed, %v", name, err)
		}
		plain := call(t, host, http.MethodGet, test.path, nil, nil)
		if plain.Header().Get("ETag") == got.Header().Get("ETag") || plain.Header().Get("Content-Type") != got.Header().Get("Content-Type") {
			t.Errorf("%s has the headers %v compressed, %v if not", name, got.Header(), plain.Header())
		}
	}
}

func TestNothingOutsideOfTheFolderCanBeRead(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(built(t, map[string]string{"private.txt": secret, "dist/index.html": page, "dist/" + script: "start()"}), "dist")
	host := newHost(t, application(), hosting.Config{DatabaseURL: noDatabase, Pages: folder})
	for _, path := range []string{
		"/../private.txt", "/%2e%2e/private.txt", "/..%2fprivate.txt", "/assets/..%2f..%2fprivate.txt", "/..%5cprivate.txt",
		"//" + filepath.Dir(folder) + "/private.txt", "/%2f" + filepath.Dir(folder) + "/private.txt",
	} {
		if got := call(t, host, http.MethodGet, path, nil, nil); strings.Contains(got.Body.String(), secret) {
			t.Errorf("%s answered %d %s", path, got.Code, got.Body)
		}
	}

	if err := os.Symlink("../private.txt", filepath.Join(folder, "link.txt")); err != nil {
		t.Fatal(err)
	}
	wantRefusedPages(t, folder, "link.txt")
}

func TestAFolderWithoutThePagesStopsTheHost(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "none")
	wantRefusedPages(t, missing, "no such file")
	wantRefusedPages(t, t.TempDir(), "index.html")
	wantRefusedPages(t, filepath.Join(built(t, nil), "index.html"), "not a directory")

	// The sources of the app also have a page, which only Vite can serve.
	sources := t.TempDir()
	if err := os.WriteFile(filepath.Join(sources, "index.html"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	wantRefusedPages(t, sources, "assets")
}

// wantRefusedPages checks that neither a host nor its command starts with these pages, and
// that both say why.
func wantRefusedPages(t *testing.T, folder, want string) {
	t.Helper()
	host, err := hosting.New(application(), hosting.Config{DatabaseURL: noDatabase, Pages: folder, Logger: slog.New(slog.DiscardHandler)})
	if err == nil {
		closeAfter(t, host)
		t.Errorf("a host starts with the pages of %s", folder)
		return
	}
	environment := settings(t, noDatabase)
	maps.Copy(environment, map[string]string{"PAGES": folder, "PORT": "0", "MIGRATE_AT_STARTUP": "true"})
	for _, err := range []error{err, run(t.Context(), hosting.Application{Title: "Test"}, environment)} {
		if err == nil || !strings.Contains(err.Error(), "PAGES") || !strings.Contains(err.Error(), want) {
			t.Errorf("the error is %v, want PAGES and %q in it", err, want)
		}
	}
}

// A page shows a long answer of the API as it arrives.
func TestAStreamedAnswerOfTheAPIIsNotHeldBack(t *testing.T) {
	t.Parallel()
	finish := make(chan struct{})
	t.Cleanup(func() { close(finish) })
	streaming := descriptor{Name: "streaming", Routes: func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "get", Method: http.MethodGet, Path: ""},
			func(context.Context, *struct{}) (*huma.StreamResponse, error) {
				return &huma.StreamResponse{Body: func(ctx huma.Context) {
					ctx.SetHeader("Content-Type", "text/plain")
					writer := ctx.BodyWriter()
					if _, err := io.WriteString(writer, "first"); err != nil {
						t.Error(err)
					}
					if flusher, ok := writer.(http.Flusher); ok {
						flusher.Flush()
					}
					<-finish
				}}, nil
			})
	}}
	host := newHost(t, application(streaming), hosting.Config{DatabaseURL: noDatabase, Pages: built(t, nil)})
	address, stop, _ := start(t, host)
	t.Cleanup(stop)

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/api/streaming", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Accept-Encoding", "gzip")
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("nothing arrives before the end of the answer: %v", err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	first := make([]byte, len("first"))
	if _, err := io.ReadFull(response.Body, first); err != nil || string(first) != "first" {
		t.Errorf("before the end of the answer, received %q, %v", first, err)
	}
}
