package host

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"github.com/cairn-go/cairn/module"
)

// pages serves the files of the app, as Vite builds them in folder.
type pages struct{ folder string }

// Descriptor declares the pages to the host, for every address that nothing else has.
func (p pages) Descriptor() module.Descriptor {
	return module.Descriptor{Name: "pages", Handlers: func(mux *http.ServeMux) { mux.Handle("/", servePages(os.DirFS(p.folder))) }}
}

// servePages gives the files of the app and, at the address of a page, the document that
// starts it.
func servePages(folder fs.FS) http.Handler {
	files := http.FileServerFS(folder)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(folder, strings.TrimPrefix(r.URL.Path, "/")); errors.Is(err, fs.ErrNotExist) {
			http.ServeFileFS(w, r, folder, "index.html")
			return
		}
		files.ServeHTTP(w, r)
	})
}
