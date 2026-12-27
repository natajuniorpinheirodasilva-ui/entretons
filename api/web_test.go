package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeWeb(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "out")
	os.MkdirAll(filepath.Join(dir, "ler"), 0o755) // Next leaves a folder next to ler.html
	os.WriteFile(filepath.Join(root, "book.db"), []byte("secret"), 0o644)
	for _, name := range []string{"index.html", "ler.html", "a.js"} {
		os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644)
	}
	for url, want := range map[string]string{"/": "index.html", "/ler": "ler.html", "/a.js": "a.js", "/nada": "", "/../book.db": "", "/..%5cbook.db": ""} {
		w := httptest.NewRecorder()
		serveWeb(dir)(w, httptest.NewRequest("GET", url, nil))
		if got := w.Body.String(); want != "" && (w.Code != 200 || got != want) || want == "" && w.Code < 400 {
			t.Errorf("%s: %d %q", url, w.Code, got)
		}
		if url == "/a.js" && !strings.HasPrefix(w.Header().Get("Content-Type"), "text/javascript") {
			t.Errorf("script served as %q", w.Header().Get("Content-Type"))
		}
	}
}
