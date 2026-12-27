package main

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveUnusedAudio(t *testing.T) {
	dir := t.TempDir()
	db, err := openDB(filepath.Join(dir, "book.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := &App{db: db, audioDir: t.TempDir()}

	used, unused, foreign := rand.Text()+".mp3", rand.Text()+".mp3", "minha musica.mp3"
	for _, name := range []string{used, unused, foreign} {
		if err := os.WriteFile(filepath.Join(app.audioDir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO pages (audio_file) VALUES (?)`, used); err != nil {
		t.Fatal(err)
	}
	if err := app.removeUnusedAudio(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{used: true, unused: false, foreign: true} {
		_, err := os.Stat(filepath.Join(app.audioDir, name))
		if got := err == nil; got != want {
			t.Errorf("%s exists = %v, want %v", name, got, want)
		}
	}
}
