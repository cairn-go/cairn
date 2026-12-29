package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cairn-go/cairn/tools/internal/archives"
)

const (
	here      = "1111111111111111111111111111111111111111"
	elsewhere = "2222222222222222222222222222222222222222"
	changelog = "# Changes\n\n## 0.2.0\n\nBooks have covers.\n\n### Breaking\n\nRename Title.\n\n## 0.1.0\n\nThe first version.\n"
)

func TestAVersionIsTaggedThenPublishedThenAnnounced(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "0.2.0", "@acme/kit", "@acme/ui")
	if err := w.publish(t); err != nil {
		t.Fatal(err)
	}
	w.did(t, "tag v0.2.0 "+here, "npm @acme/kit latest", "npm @acme/ui latest", "notes v0.2.0")
	if want := "Books have covers.\n\n### Breaking\n\nRename Title.\n"; w.notes != want {
		t.Errorf("the notes are %q, not %q", w.notes, want)
	}
}

func TestAPreReleaseIsNotInstalledByDefault(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "0.2.0-rc.1", "@acme/kit")
	if err := w.publish(t); err != nil {
		t.Fatal(err)
	}
	w.did(t, "tag v0.2.0-rc.1 "+here, "npm @acme/kit next", "notes v0.2.0-rc.1 prerelease")
}

func TestAPublicationThatFailedHalfwayIsCompleted(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "0.2.0", "@acme/kit", "@acme/ui")
	w.npmRefuses = "@acme/ui"
	if err := w.publish(t); err == nil || !strings.Contains(err.Error(), "@acme/ui is not published") {
		t.Fatalf("npm refused a package, and the error is: %v", err)
	}
	w.did(t, "tag v0.2.0 "+here, "npm @acme/kit latest")

	w.npmRefuses, w.done = "", nil
	if err := w.publish(t); err != nil {
		t.Fatal(err)
	}
	w.did(t, "npm @acme/ui latest", "notes v0.2.0")

	w.done = nil
	if err := w.publish(t); err != nil {
		t.Fatal(err)
	}
	w.did(t)
}

func TestNothingIsPublishedWhenAPackageWouldFail(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		spoil func(w *world)
		want  string
	}{
		"it does not exist":           {func(w *world) { delete(w.versions, "@acme/ui") }, "@acme/ui: npm does not have this package"},
		"it has no trusted publisher": {func(w *world) { w.untrusted = "@acme/ui" }, "@acme/ui: npm does not trust this workflow"},
		"it has another content":      {func(w *world) { w.versions["@acme/ui"]["0.2.0"] = "sha512-other" }, "@acme/ui: npm has another content under 0.2.0"},
		"the job has no identity":     {func(w *world) { w.release.npm.identityURL = "" }, "id-token: write"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, "0.2.0", "@acme/kit", "@acme/ui")
			test.spoil(w)
			if err := w.publish(t); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("the error is %v, without %q", err, test.want)
			}
			w.did(t)
		})
	}
}

func TestNumbersThatCannotBePublishedAreRefused(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ version, tags, want string }{
		"with a v":          {"v0.2.0", "", "is not a version"},
		"without a patch":   {"0.2", "", "is not a version"},
		"with build data":   {"0.2.0+today", "", "is not a version"},
		"empty":             {"", "", "is not a version"},
		"of another path":   {"2.0.0", "", "from v2 on"},
		"without notes":     {"0.3.0", "", "CHANGELOG.md says nothing"},
		"of another commit": {"0.2.0", elsewhere + "\trefs/tags/v0.2.0\n", "a number is never reused"},
		"annotated there":   {"0.2.0", here + "\trefs/tags/v0.2.0\n" + elsewhere + "\trefs/tags/v0.2.0^{}\n", "a number is never reused"},
		"below another":     {"0.1.0", here + "\trefs/tags/v0.2.0\n", "v0.1.0 is not above it"},
		"prepared too late": {"0.2.0-rc.2", here + "\trefs/tags/v0.2.0\n", "v0.2.0-rc.2 is not above it"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, test.version)
			w.tags = test.tags
			if _, err := w.release.check(t.Context()); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("the error is %v, without %q", err, test.want)
			}
		})
	}
}

func TestAVersionFollowsItsPreRelease(t *testing.T) {
	t.Parallel()
	w := newWorld(t, "0.2.0")
	w.tags = elsewhere + "\trefs/tags/v0.2.0-rc.1\n" + elsewhere + "\trefs/tags/other\n"
	if _, err := w.release.check(t.Context()); err != nil {
		t.Error(err)
	}
}

// world stands for GitHub and npm.
type world struct {
	release release
	folder  string
	tags    string
	// versions are the sums that npm knows, by package then by version.
	versions map[string]map[string]string
	// untrusted has no trusted publisher, and npm fails to publish npmRefuses.
	untrusted, npmRefuses string
	notes                 string
	releases              []string
	done                  []string
	lock                  sync.Mutex
}

// newWorld has these packages, at an older version on npm and packed at this one.
func newWorld(t *testing.T, version string, packages ...string) *world {
	t.Helper()
	w := &world{folder: t.TempDir(), versions: map[string]map[string]string{}}
	for _, name := range packages {
		w.versions[name] = map[string]string{"0.1.0": "sha512-old"}
		writeArchive(t, w.folder, name, version)
	}
	server := httptest.NewServer(w)
	t.Cleanup(server.Close)
	w.release = release{
		version: version, changelog: changelog, repository: "acme/kit", command: w.command,
		npm:      npm{registry: server.URL, identityURL: server.URL + "/identity?api=1", identityAuth: "job"},
		patience: 5 * time.Second, pause: time.Millisecond,
	}
	return w
}

func (w *world) publish(t *testing.T) error {
	t.Helper()
	return w.release.publish(t.Context(), w.folder)
}

func (w *world) did(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(w.done, want) {
		t.Errorf("it did %q, not %q", w.done, want)
	}
}

func (w *world) command(_ context.Context, input, name string, args ...string) (string, error) {
	w.lock.Lock()
	defer w.lock.Unlock()
	after := func(option string) string {
		if at := slices.Index(args, option); at >= 0 {
			return args[at+1]
		}
		return ""
	}
	switch line := name + " " + strings.Join(args, " "); {
	case line == "git rev-parse HEAD":
		return here + "\n", nil
	case line == "git ls-remote --tags origin":
		return w.tags, nil
	case strings.HasPrefix(line, "gh api --method POST repos/acme/kit/git/refs --raw-field ref=refs/tags/"):
		tag := strings.TrimPrefix(after("--raw-field"), "ref=refs/tags/")
		commit := strings.TrimPrefix(args[len(args)-1], "sha=")
		w.tags += commit + "\trefs/tags/" + tag + "\n"
		w.done = append(w.done, "tag "+tag+" "+commit)
		return "", nil
	case strings.HasPrefix(line, "npm publish "):
		return "", w.npmPublish(args[1], after("--tag"))
	case strings.HasPrefix(line, "gh api --paginate repos/acme/kit/releases"):
		return strings.Join(w.releases, "\n"), nil
	case strings.HasPrefix(line, "gh release create "):
		w.notes, w.releases = input, append(w.releases, args[2])
		did := "notes " + args[2]
		if slices.Contains(args, "--prerelease") {
			did += " prerelease"
		}
		w.done = append(w.done, did)
		return "", nil
	default:
		return "", fmt.Errorf("unexpected command: %s", line)
	}
}

func (w *world) npmPublish(path, tag string) error {
	found, err := archives.Read(w.folder, w.release.version)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(found, func(one archives.Package) bool { return one.Path == path })
	if at < 0 || found[at].Name == w.npmRefuses {
		return errors.New("npm failed")
	}
	if tag == "" {
		tag = "latest"
	}
	w.versions[found[at].Name][w.release.version] = found[at].Integrity()
	w.done = append(w.done, "npm "+found[at].Name+" "+tag)
	return nil
}

// ServeHTTP answers for the registry of npm, and for the identity that GitHub gives.
func (w *world) ServeHTTP(response http.ResponseWriter, r *http.Request) {
	w.lock.Lock()
	defer w.lock.Unlock()
	const exchange = "/-/npm/v1/oidc/token/exchange/package/"
	name, exchanged := strings.CutPrefix(r.URL.Path, exchange)
	switch {
	case r.URL.Path == "/identity":
		if r.Header.Get("Authorization") != "Bearer job" || r.URL.Query().Get("audience") != "npm:127.0.0.1" {
			http.Error(response, "", http.StatusUnauthorized)
			return
		}
		_, _ = response.Write([]byte(`{"value":"identity"}`))
	case exchanged:
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer identity" || name == w.untrusted {
			http.Error(response, "", http.StatusUnauthorized)
			return
		}
		_, _ = response.Write([]byte(`{"token":"for one package"}`))
	default:
		known, ok := w.versions[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(response, r)
			return
		}
		versions := map[string]any{}
		for version, integrity := range known {
			versions[version] = map[string]any{"dist": map[string]string{"integrity": integrity}}
		}
		_ = json.NewEncoder(response).Encode(map[string]any{"versions": versions})
	}
}

func writeArchive(t *testing.T, folder, name, version string) {
	t.Helper()
	manifest := fmt.Sprintf(`{"name":%q,"version":%q}`, name, version)
	var content bytes.Buffer
	zipped := gzip.NewWriter(&content)
	files := tar.NewWriter(zipped)
	err := files.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o600, Size: int64(len(manifest))})
	if err == nil {
		_, err = files.Write([]byte(manifest))
	}
	if err := errors.Join(err, files.Close(), zipped.Close()); err != nil {
		t.Fatal(err)
	}
	file := strings.NewReplacer("@", "", "/", "-").Replace(name) + "-" + version + ".tgz"
	if err := os.WriteFile(filepath.Join(folder, file), content.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}
