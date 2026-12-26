package webui

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Register serves an independently built frontend without embedding its files.
// API misses stay 404 and never fall back to index.html.
func Register(mux *http.ServeMux, dir string) {
	if dir == "" {
		return
	}
	root := os.DirFS(dir)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if clean == "api" || strings.HasPrefix(clean, "api/") || strings.Contains(clean, "\\") || strings.HasPrefix(clean, ".") || strings.Contains(clean, "/.") {
			http.NotFound(w, r)
			return
		}
		if info, err := fs.Stat(root, clean); err == nil && !info.IsDir() {
			if strings.HasPrefix(clean, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else if clean != "index.html" {
				w.Header().Set("Cache-Control", "public, max-age=86400")
			}
			http.ServeFile(w, r, filepath.Join(dir, filepath.FromSlash(clean)))
			return
		}
		if path.Ext(clean) != "" {
			http.NotFound(w, r)
			return
		}
		if _, err := fs.Stat(root, "index.html"); err != nil {
			http.Error(w, "Frontend has not been built", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	})
}
