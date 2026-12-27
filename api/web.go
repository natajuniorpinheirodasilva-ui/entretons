package main

import (
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func init() {
	// Windows' MIME registry is unreliable, and a browser refuses scripts and styles of the wrong type.
	for ext, kind := range map[string]string{
		".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
		".txt": "text/plain; charset=utf-8", ".svg": "image/svg+xml", ".woff2": "font/woff2", ".json": "application/json",
		".webmanifest": "application/manifest+json",
	} {
		mime.AddExtensionType(ext, kind)
	}
}

// serveWeb serves the screens, which "npm run build" leaves in dir as plain files (/ler is ler.html).
func serveWeb(dir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := path.Clean(r.URL.Path)
		if name == "/" {
			name = "/index"
		}
		if path.Ext(name) == "" {
			name += ".html"
		}
		// Next asks for "ler/__next.ler.__PAGE__.txt" but its build writes "ler/__next.ler/__PAGE__.txt".
		if folder, ok := strings.CutSuffix(name, ".__PAGE__.txt"); ok && path.Dir(name) != "/" {
			name = folder + "/__PAGE__.txt"
		}
		file := filepath.Join(dir, filepath.FromSlash(name))
		if info, err := os.Stat(file); err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(name, "/_next/static/") { // these names change with their content
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFile(w, r, file)
	}
}
