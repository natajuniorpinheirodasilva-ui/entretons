// Entretons: serves the screens and stores the books (SQLite) and their audio files (disk).
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type App struct {
	db       *sql.DB
	audioDir string
}

func main() {
	// "-janela" is how the desktop shortcut starts it: see criar-atalho.ps1.
	window := len(os.Args) > 1 && os.Args[1] == "-janela"
	if err := run(window); err != nil {
		if window {
			alert("O Entretons não abriu.\n\n" + err.Error())
		}
		log.Fatal(err)
	}
}

func run(window bool) error {
	addr := env("ADDR", "127.0.0.1:3000")
	url := "http://" + strings.Replace(addr, "127.0.0.1", "localhost", 1)
	if window {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if err := os.Chdir(filepath.Dir(exe)); err != nil { // the folders below are relative to it
			return err
		}
	}
	webDir := env("WEB_DIR", filepath.Join("..", "web", "out"))
	// Before anything else, so that two of them never use the same data.
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		if window {
			for range 20 { // the other one may still be opening
				if showRunning() {
					return nil
				}
				time.Sleep(100 * time.Millisecond)
			}
			if isRunning(url) { // without a window: started in a terminal
				return openBrowser(url)
			}
		}
		return err
	}

	dataDir := env("DATA_DIR", filepath.Join("..", "data"))
	audioDir := filepath.Join(dataDir, "audio")
	if err := os.MkdirAll(audioDir, 0o755); err != nil {
		return err
	}
	db, err := openDB(filepath.Join(dataDir, "book.db"))
	if err != nil {
		return err
	}
	app := &App{db: db, audioDir: audioDir}
	if err := app.purge(); err != nil {
		log.Printf("purge: %v", err)
	}
	if err := app.removeUnusedAudio(); err != nil {
		log.Printf("remove unused audio: %v", err)
	}
	if err := app.addExample(env("EXAMPLE_DIR", filepath.Join("..", "exemplo"))); err != nil {
		log.Printf("add the example: %v", err)
	}

	mux := app.routes()
	mux.HandleFunc("GET /", serveWeb(webDir))
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Entretons is at %s", url)
	if !window {
		return srv.Serve(listener)
	}

	stopped := make(chan error, 1)
	go func() { stopped <- srv.Serve(listener) }()
	profile, err := filepath.Abs(filepath.Join(dataDir, "webview"))
	if err != nil {
		return err
	}
	err = runWindow(url, filepath.Join(webDir, "entretons.ico"), profile)
	if errors.Is(err, errNoWebView) {
		if err := openBrowser(url); err != nil {
			return err
		}
		return <-stopped
	}
	if err != nil {
		return err
	}
	// The last words written may still be on their way to the book.
	ending, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(ending)
	return db.Close()
}

// isRunning tells whether what is at url is this app, and not another program on the same port.
func isRunning(url string) bool {
	client := http.Client{Timeout: 10 * time.Second}
	res, err := client.Get(url + "/api/books")
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var books []Book
	return res.StatusCode == 200 && json.NewDecoder(res.Body).Decode(&books) == nil
}

func (a *App) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/books", a.handleListBooks)
	mux.HandleFunc("POST /api/books", a.handleCreateBook)
	mux.HandleFunc("POST /api/books/import", a.handleImportBook)
	mux.HandleFunc("GET /api/books/{book}", a.handleGetBook)
	mux.HandleFunc("PUT /api/books/{book}", a.handleRenameBook)
	mux.HandleFunc("DELETE /api/books/{book}", a.handleDeleteBook)
	mux.HandleFunc("POST /api/books/{book}/restore", a.handleRestoreBook)
	mux.HandleFunc("POST /api/books/{book}/erase", a.handleEraseBook)
	mux.HandleFunc("PUT /api/books/{book}/format", a.ofBook(a.handleSetFormat))
	mux.HandleFunc("GET /api/books/{book}/cover", a.handleGetCover)
	mux.HandleFunc("PUT /api/books/{book}/cover", a.ofBook(a.handleSetCover))
	mux.HandleFunc("DELETE /api/books/{book}/cover", a.ofBook(a.handleRemoveCover))
	mux.HandleFunc("GET /api/books/{book}/pages", a.ofBook(a.handleListPages))
	mux.HandleFunc("POST /api/books/{book}/pages", a.ofBook(a.handleCreatePage))
	mux.HandleFunc("POST /api/books/{book}/pages/move", a.ofBook(a.handleMovePages))
	mux.HandleFunc("POST /api/books/{book}/pages/delete", a.ofBook(a.handleDeletePages))
	mux.HandleFunc("POST /api/books/{book}/pages/restore", a.ofBook(a.handleRestorePages))
	mux.HandleFunc("POST /api/books/{book}/import", a.ofBook(a.handleImport))
	mux.HandleFunc("GET /api/books/{book}/default-song", a.ofBook(a.handleGetDefault))
	mux.HandleFunc("PUT /api/books/{book}/default-song", a.ofBook(a.handleSetDefault))
	mux.HandleFunc("PUT /api/books/{book}/default-song/range", a.ofBook(a.handleDefaultRange))
	mux.HandleFunc("DELETE /api/books/{book}/default-song", a.ofBook(a.handleRemoveDefault))
	mux.HandleFunc("PUT /api/pages/{id}", a.handleSaveText)
	mux.HandleFunc("PUT /api/pages/{id}/audio", a.handleSetAudio)
	mux.HandleFunc("DELETE /api/pages/{id}/audio", a.handleRemoveAudio)
	mux.HandleFunc("PUT /api/pages/{id}/audio/range", a.handleSetRange)
	mux.HandleFunc("POST /api/pages/{id}/audio/make-default", a.handleMakeDefault)
	mux.HandleFunc("PUT /api/pages/{id}/music", a.handleSetMusic)
	mux.HandleFunc("PUT /api/pages/{id}/chapter", a.handleSetChapter)
	mux.HandleFunc("GET /api/sounds", a.handleListSounds)
	mux.HandleFunc("POST /api/sounds", a.handleAddSound)
	mux.HandleFunc("PUT /api/sounds/{id}", a.handleSetSoundVolume)
	mux.HandleFunc("DELETE /api/sounds/{id}", a.handleDeleteSound)
	mux.HandleFunc("GET /api/audio/{file}", a.handleAudioFile)
	return mux
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
