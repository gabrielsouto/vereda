package app

import (
	"io/fs"
	"net/http"
	"strings"
)

func pluginAssets(assets fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		if fs.ValidPath(name) && !strings.HasPrefix(name, ".") && !strings.Contains(name, "/.") {
			if file, err := fs.Stat(assets, name); err == nil && file.Mode().IsRegular() {
				http.ServeFileFS(w, r, assets, name)
				return
			}
		}
		http.NotFound(w, r)
	})
}
