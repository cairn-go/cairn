package hosting

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	pageFile = "index.html"
	// assetsFolder holds the files that Vite names with a hash of their content.
	assetsFolder = "assets"
	signInPrefix = "/auth"
)

// pages are the files of an app, by their names from its folder. They are read once, when
// the host starts: a request cannot reach anything else, whatever its path.
type pages map[string]pageAsset

type pageAsset struct {
	contentType string
	content     []byte
	// compressed is the content for the browsers that accept gzip, nil when it would gain
	// nothing.
	compressed []byte
	// etag comes from the content: the files of an image may all have the same date.
	etag string
}

func newPageAsset(name string, content []byte) (pageAsset, error) {
	contentType := mime.TypeByExtension(path.Ext(name))
	if contentType == "" {
		contentType = http.DetectContentType(content)
	}
	asset := pageAsset{contentType: contentType, content: content, etag: fmt.Sprintf("%x", sha256.Sum256(content))}
	if !isText(contentType) {
		return asset, nil
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(content); err != nil {
		return pageAsset{}, err
	}
	if err := writer.Close(); err != nil {
		return pageAsset{}, err
	}
	if compressed.Len() < len(content) {
		asset.compressed = compressed.Bytes()
	}
	return asset, nil
}

// isText tells the files that gzip makes smaller: pictures and fonts already are.
func isText(contentType string) bool {
	mediaType, _, _ := strings.Cut(contentType, ";")
	switch mediaType {
	case "application/javascript", "application/json", "application/manifest+json", "image/svg+xml":
		return true
	default:
		return strings.HasPrefix(mediaType, "text/")
	}
}

// readPages reads the folder of an app, as Vite builds it. Its errors speak of the setting
// that gives the folder.
func readPages(folder string) (_ pages, err error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		// Without the path: no error quotes a setting.
		if failure, ok := errors.AsType[*fs.PathError](err); ok {
			err = failure.Err
		}
		return nil, fmt.Errorf("open the folder of PAGES: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	// The sources of an app have a page too, but no assets. Reading them all, with their
	// packages, would be long.
	page, pageErr := root.Stat(pageFile)
	assets, assetsErr := root.Stat(assetsFolder)
	if pageErr != nil || assetsErr != nil || !page.Mode().IsRegular() || !assets.IsDir() {
		return nil, fmt.Errorf("the folder of PAGES does not hold the pages of an app, once built: it needs the file %s and the folder %s", pageFile, assetsFolder)
	}

	files := root.FS()
	read := pages{}
	err = fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(files, name) // fails for a link that leads out of the folder
		if err != nil {
			return err
		}
		read[name], err = newPageAsset(name, content)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read the folder of PAGES: %w", err)
	}
	return read, nil
}

// ServeHTTP answers a file of the app or, at any other address, its page, which finds what
// to show by the address.
func (p pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	file, found := p[strings.TrimPrefix(r.URL.Path, "/")]
	if !found {
		// A missing asset belongs to another version: the page in its place would be read
		// as a script.
		if address := r.URL.Path + "/"; strings.HasPrefix(address, "/"+assetsFolder+"/") || strings.HasPrefix(address, signInPrefix+"/") {
			http.NotFound(w, r)
			return
		}
		file = p[pageFile]
	}
	header := w.Header()
	header.Set("Content-Type", file.contentType)
	content, etag := file.content, file.etag
	if file.compressed != nil {
		header.Set("Vary", "Accept-Encoding")
		if acceptsGzip(r.Header) {
			header.Set("Content-Encoding", "gzip")
			content, etag = file.compressed, file.etag+"-gzip"
		}
	}
	header.Set("ETag", `"`+etag+`"`)
	header.Set("Cache-Control", "no-cache") // asked again each time, to see a new version
	if strings.HasPrefix(r.URL.Path, "/"+assetsFolder+"/") {
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
}

// acceptsGzip reads the header Accept-Encoding, such as "gzip, br;q=0.5, *;q=0".
func acceptsGzip(header http.Header) bool {
	accepted := false
	for coding := range strings.SplitSeq(strings.Join(header.Values("Accept-Encoding"), ","), ",") {
		name, parameter, _ := strings.Cut(coding, ";")
		weight, err := strconv.ParseFloat(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(parameter)), "q="), 64)
		wanted := err != nil || weight > 0 // without a weight, it is 1
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "gzip":
			return wanted // whatever "*" says of the others
		case "*":
			accepted = wanted
		}
	}
	return accepted
}
