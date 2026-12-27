package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestExample(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "book.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := &App{db: db, audioDir: t.TempDir()}
	get := func(path string, into any) {
		t.Helper()
		w := httptest.NewRecorder()
		app.routes().ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("GET %s = %d", path, w.Code)
		}
		if into != nil {
			if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
				t.Fatal(err)
			}
		}
	}
	dir := filepath.Join("..", "exemplo")
	for range 2 { // the second time it is already there
		if err := app.addExample(dir); err != nil {
			t.Fatal(err)
		}
	}
	var books []Book
	get("/api/books", &books)
	if len(books) != 1 || books[0].Format == nil || !books[0].HasMusic {
		t.Fatalf("books = %+v", books)
	}
	book := fmt.Sprintf("/api/books/%d", books[0].ID)
	get(book+"/cover", nil)

	var sounds []Sound
	get("/api/sounds", &sounds)
	known := map[string]bool{}
	for _, s := range sounds {
		known[fmt.Sprint(s.ID)] = true
		get("/api/audio/"+s.AudioFile, nil)
	}
	var pages []Page
	get(book+"/pages", &pages)
	marks, songs := 0, 0
	for _, p := range pages {
		for _, m := range soundMark.FindAllStringSubmatch(p.HTML, -1) {
			marks++
			if !known[m[1]] {
				t.Errorf("page %d plays an unknown sound %q", p.ID, m[1])
			}
		}
		if p.AudioFile != "" {
			songs++
			get("/api/audio/"+p.AudioFile, nil)
		}
	}
	if len(pages) != 34 || marks != 17 || songs != 7 {
		t.Errorf("%d pages, %d marks, %d songs", len(pages), marks, songs)
	}

	if _, err := db.Exec(`DELETE FROM pages; DELETE FROM books`); err != nil {
		t.Fatal(err)
	}
	if err := app.addExample(dir); err != nil {
		t.Fatal(err)
	}
	get("/api/books", &books)
	if len(books) != 0 {
		t.Error("the example came back after being deleted")
	}
}
