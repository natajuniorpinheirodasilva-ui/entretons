package main

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A book from the first version must open with its pages intact and gain the new columns.
func TestOldBookAndRange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`
		CREATE TABLE pages (id INTEGER PRIMARY KEY AUTOINCREMENT, text TEXT NOT NULL DEFAULT '', audio_file TEXT NOT NULL DEFAULT '', audio_name TEXT NOT NULL DEFAULT '');
		CREATE TABLE book (id INTEGER PRIMARY KEY CHECK (id = 1), title TEXT NOT NULL DEFAULT '');
		CREATE TABLE default_song (id INTEGER PRIMARY KEY CHECK (id = 1), audio_file TEXT, audio_name TEXT, audio_start REAL, audio_end REAL, audio_loop INTEGER);
		INSERT INTO book VALUES (1, 'Velho');
		INSERT INTO default_song VALUES (1, 'd.mp3', 'D', 3, 9, 0);
		INSERT INTO pages (text, audio_file) VALUES ('antigo', 'a.mp3')`); err != nil {
		t.Fatal(err)
	}
	old.Close()

	for range 2 { // opening twice must be harmless
		db, err := openDB(path)
		if err != nil {
			t.Fatal(err)
		}
		db.Close()
	}
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := &App{db: db, audioDir: t.TempDir()}
	call := func(method, url, body string) (int, string) {
		w := httptest.NewRecorder()
		app.routes().ServeHTTP(w, httptest.NewRequest(method, url, strings.NewReader(body)))
		return w.Code, w.Body.String()
	}
	if code, body := call("GET", "/api/books/1", ""); code != 200 || !strings.Contains(body, `"title":"Velho"`) {
		t.Errorf("old book: %d %s", code, body)
	}
	if s, err := defaultSong(db, 1); err != nil || s != (Song{"d.mp3", "D", 3, 9, false}) {
		t.Errorf("old default song: %+v %v", s, err)
	}
	for _, c := range []struct {
		url, body string
		want      int
	}{
		{"/api/pages/1/audio/range", `{"start":121,"end":150.5,"loop":false}`, http.StatusOK},
		{"/api/pages/1/audio/range", `{"start":121,"end":100}`, http.StatusBadRequest},
		{"/api/pages/1/audio/range", `{"start":-1}`, http.StatusBadRequest},
		{"/api/pages/9/audio/range", `{"start":1}`, http.StatusNotFound},
		{"/api/pages/1/music", `{"silent":true,"songLast":true}`, http.StatusOK},
		{"/api/pages/1/chapter", `{"title":" O Vale "}`, http.StatusOK},
	} {
		if code, body := call("PUT", c.url, c.body); code != c.want {
			t.Errorf("%s %s: got %d %s", c.url, c.body, code, body)
		}
	}
	_, body := call("GET", "/api/books/1/pages", "")
	var pages []Page
	if err := json.Unmarshal([]byte(body), &pages); err != nil {
		t.Fatal(err)
	}
	want := Page{ID: 1, HTML: "<p>antigo</p>", Text: "antigo", Chapter: "O Vale", Song: Song{"a.mp3", "", 121, 150.5, false}, Silent: true, SongLast: true}
	if len(pages) != 1 || pages[0] != want {
		t.Errorf("got %+v", pages)
	}

	if code, body := call("PUT", "/api/pages/1", `{"html":"<p>um <b>dois</b></p>"}`); code != 200 {
		t.Errorf("save: %d %s", code, body)
	}
	if _, body := call("GET", "/api/books/1/pages", ""); !strings.Contains(body, `"text":"um dois"`) || !strings.Contains(body, `strong`) {
		t.Errorf("saved page is %s", body)
	}
	if code, body := call("PUT", "/api/books/1", `{"title":" Trym "}`); code != 200 || !strings.Contains(body, `"Trym"`) {
		t.Errorf("title: %d %s", code, body)
	}

	// The page's song becomes the default, keeping its times, and survives the cleanup of unused files.
	file := rand.Text() + ".mp3"
	if err := os.WriteFile(filepath.Join(app.audioDir, file), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE pages SET audio_file = ?`, file); err != nil {
		t.Fatal(err)
	}
	call("DELETE", "/api/books/1/default-song", "")
	if code, body := call("GET", "/api/books/1/default-song", ""); code != 200 || strings.TrimSpace(body) != "null" {
		t.Errorf("no default yet: %d %s", code, body)
	}
	if code, body := call("POST", "/api/pages/1/audio/make-default", ""); code != 200 {
		t.Errorf("make default: %d %s", code, body)
	}
	if code, _ := call("POST", "/api/pages/1/audio/make-default", ""); code != 404 {
		t.Errorf("a page without song cannot be the default, got %d", code)
	}
	if s, err := defaultSong(db, 1); err != nil || s != (Song{file, "", 121, 150.5, false}) {
		t.Errorf("default is %+v, %v", s, err)
	}
	if err := app.removeUnusedAudio(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(app.audioDir, file)); err != nil {
		t.Error("cleanup deleted the default song")
	}
	if code, _ := call("DELETE", "/api/books/1/default-song", ""); code != 200 {
		t.Errorf("remove default: %d", code)
	}
	if _, err := os.Stat(filepath.Join(app.audioDir, file)); err == nil {
		t.Error("removed default left its file behind")
	}
}

// Two books must never see or touch each other's pages and songs.
func TestLibrary(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "book.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := &App{db: db, audioDir: t.TempDir()}
	send := func(want int, method, url, file, content string, out any) {
		t.Helper()
		body, kind := strings.NewReader(content), "application/json"
		if file != "" {
			var form bytes.Buffer
			m := multipart.NewWriter(&form)
			f, _ := m.CreateFormFile("file", file)
			f.Write([]byte(content))
			m.Close()
			body, kind = strings.NewReader(form.String()), m.FormDataContentType()
		}
		r := httptest.NewRequest(method, url, body)
		r.Header.Set("Content-Type", kind)
		w := httptest.NewRecorder()
		app.routes().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d %s", method, url, w.Code, w.Body)
		}
		if out != nil {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var books []Book
	if send(200, "GET", "/api/books", "", "", &books); len(books) != 0 {
		t.Fatalf("a new library has %v", books)
	}
	var one, two Book
	send(201, "POST", "/api/books", "", `{"title":" Um "}`, &one)
	send(201, "POST", "/api/books/import", "As_Duas  Luas.txt", "Capítulo 1\n\nEra uma vez.", &two)
	if one.Title != "Um" || two.Title != "As Duas Luas" || two.Letters == 0 {
		t.Errorf("got %+v and %+v", one, two)
	}
	in := func(b Book, rest string) string { return fmt.Sprintf("/api/books/%d%s", b.ID, rest) }
	var pages []Page
	if send(200, "GET", in(one, "/pages"), "", "", &pages); len(pages) != 1 || pages[0].Text != "" {
		t.Errorf("a new book should have one blank page: %+v", pages)
	}
	// Importing into the blank book replaces its blank page and leaves the other book alone.
	send(201, "POST", in(one, "/import"), "a.txt", "Outro texto.", nil)
	send(200, "GET", in(one, "/pages"), "", "", &pages)
	if len(pages) != 1 || pages[0].Text != "Outro texto." {
		t.Errorf("imported %+v", pages)
	}
	send(200, "PUT", in(one, "/default-song"), "a.mp3", "x", nil)
	send(200, "PUT", in(two, "/default-song"), "b.mp3", "x", nil)
	send(200, "PUT", fmt.Sprintf("/api/pages/%d/audio", pages[0].ID), "c.mp3", "x", nil)
	send(200, "POST", in(two, "/pages/delete"), "", fmt.Sprintf(`{"ids":[%d]}`, pages[0].ID), nil) // not its page
	send(200, "GET", in(one, "/pages"), "", "", &pages)
	if len(pages) != 1 {
		t.Error("deleting pages of a book took them from another")
	}
	if send(200, "GET", "/api/books", "", "", &books); len(books) != 2 || !books[0].HasMusic || !books[1].HasMusic {
		t.Errorf("library is %+v", books)
	}
	send(200, "DELETE", in(one, ""), "", "", nil)
	send(200, "POST", in(one, "/restore"), "", "", nil)
	const png = "\x89PNG\r\n\x1a\n...."
	send(200, "PUT", in(one, "/cover"), "", png, &one)
	if one.CoverAt == 0 {
		t.Error("cover not kept")
	}
	send(200, "GET", in(one, "/cover"), "", "", nil)
	send(415, "PUT", in(one, "/cover"), "", "<svg onload=x>", nil)
	send(200, "DELETE", in(one, "/cover"), "", "", nil)
	send(404, "GET", in(one, "/cover"), "", "", nil)
	var sound Sound
	send(201, "POST", "/api/sounds", "Trovão.mp3", "x", &sound)
	if sound.Name != "Trovão" {
		t.Errorf("sound is %+v", sound)
	}
	send(200, "PUT", fmt.Sprintf("/api/sounds/%d", sound.ID), "", `{"volume":0.4}`, nil)
	send(400, "PUT", fmt.Sprintf("/api/sounds/%d", sound.ID), "", `{"volume":4}`, nil)
	if err := app.removeUnusedAudio(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(app.audioDir, sound.AudioFile)); err != nil {
		t.Error("cleanup deleted a sound effect")
	}
	send(200, "DELETE", fmt.Sprintf("/api/sounds/%d", sound.ID), "", "", nil)
	if _, err := os.Stat(filepath.Join(app.audioDir, sound.AudioFile)); err == nil {
		t.Error("deleted sound left its file behind")
	}
	send(200, "POST", in(one, "/erase"), "", "", nil) // only what was deleted before
	send(200, "GET", in(one, ""), "", "", nil)
	send(200, "DELETE", in(one, ""), "", "", nil)
	if send(200, "GET", "/api/books?deleted=1", "", "", &books); len(books) != 1 || books[0].ID != one.ID {
		t.Errorf("deleted books: %+v", books)
	}
	clean := func() int {
		if err := errors.Join(app.purge(), app.removeUnusedAudio()); err != nil {
			t.Fatal(err)
		}
		left, _ := os.ReadDir(app.audioDir)
		return len(left)
	}
	if n := clean(); n != 3 {
		t.Errorf("%d audio files, but a book deleted now can still come back", n)
	}
	send(200, "POST", in(one, "/erase"), "", "", nil)
	if n := clean(); n != 1 {
		t.Errorf("%d audio files left, want the other book's only", n)
	}
	if s, err := defaultSong(db, two.ID); err != nil || s.AudioName != "b.mp3" {
		t.Errorf("the other book lost its song: %+v %v", s, err)
	}
	send(404, "GET", in(one, "/pages"), "", "", nil)
	send(404, "POST", in(one, "/pages"), "", "", nil)
	send(404, "GET", in(one, ""), "", "", nil)
}

func TestArrange(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "book.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := &App{db: db, audioDir: t.TempDir()}
	call := func(url, body string) {
		t.Helper()
		w := httptest.NewRecorder()
		if app.routes().ServeHTTP(w, httptest.NewRequest("POST", url, strings.NewReader(body))); w.Code != 200 {
			t.Fatalf("%s: %d %s", url, w.Code, w.Body)
		}
	}
	for range 2 {
		if _, err := app.createBook("", []draft{{"<p>a</p>", "a"}, {"<p>b</p>", "b"}, {"<p>c</p>", "c"}, {"<p>d</p>", "d"}}, nil); err != nil {
			t.Fatal(err)
		}
	}
	// Each page as its text, with the song it has.
	check := func(what, one, two string) {
		t.Helper()
		for i, want := range []string{one, two} {
			w := httptest.NewRecorder()
			app.routes().ServeHTTP(w, httptest.NewRequest("GET", fmt.Sprintf("/api/books/%d/pages", i+1), nil))
			var pages []Page
			json.Unmarshal(w.Body.Bytes(), &pages)
			got := ""
			for _, p := range pages {
				got += p.Text + p.AudioFile
			}
			if got != want {
				t.Errorf("%s: book %d is %q, want %q", what, i+1, got, want)
			}
		}
	}
	db.Exec(`UPDATE pages SET audio_file = '*' WHERE id = 2`)
	check("start", "ab*cd", "abcd")
	call("/api/books/1/pages", `{"before":2,"html":"<h2>n</h2>"}`)
	check("insert", "anb*cd", "abcd")
	call("/api/books/1/pages/move", `{"ids":[3,4],"before":1}`)
	check("move up", "cdanb*", "abcd")
	call("/api/books/1/pages/move", `{"ids":[3,4]}`)
	check("move to the end", "anb*cd", "abcd")
	call("/api/books/1/pages/delete", `{"ids":[2,3]}`)
	check("delete, and the song goes on", "and*", "abcd")
	call("/api/books/1/pages/move", `{"ids":[1]}`)
	call("/api/books/1/pages/restore", `{"ids":[3,2]}`)
	check("restore in place", "nb*cda", "abcd")
	call("/api/books/2/pages/move", `{"ids":[2,3],"before":6}`)
	check("to another book", "nda", "ab*cbcd")
	db.Exec(`UPDATE pages SET song_last = 1 WHERE id = 2`)
	call("/api/books/2/pages/delete", `{"ids":[2]}`)
	check("delete, with a song only for that page", "nda", "acbcd")
	call("/api/books/2/pages/restore", `{"ids":[2]}`)
	check("restore it", "nda", "ab*cbcd")
}
