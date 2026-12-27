// Entretons: serves the screens and stores the books (SQLite) and their audio files (disk).
package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type App struct {
	db       *sql.DB
	audioDir string
}

func main() {
	addr := env("ADDR", "127.0.0.1:3000")
	dataDir := env("DATA_DIR", filepath.Join("..", "data"))
	audioDir := filepath.Join(dataDir, "audio")
	if err := os.MkdirAll(audioDir, 0o755); err != nil {
		log.Fatal(err)
	}
	db, err := openDB(filepath.Join(dataDir, "book.db"))
	if err != nil {
		log.Fatal(err)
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
	mux.HandleFunc("GET /", serveWeb(env("WEB_DIR", filepath.Join("..", "web", "out"))))
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Entretons is at http://%s", addr)
	log.Fatal(srv.ListenAndServe())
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
