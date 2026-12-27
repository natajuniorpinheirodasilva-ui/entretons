package main

import (
	"database/sql"
	"errors"
	"net/http"
)

type queryer interface {
	QueryRow(query string, args ...any) *sql.Row
}

// defaultSong returns the zero Song when none was chosen for the book.
func defaultSong(q queryer, book any) (Song, error) {
	var s Song
	err := q.QueryRow(`SELECT audio_file, audio_name, audio_start, audio_end, audio_loop FROM books WHERE id = ?`, book).
		Scan(&s.AudioFile, &s.AudioName, &s.AudioStart, &s.AudioEnd, &s.AudioLoop)
	return s, err
}

const replaceDefault = `UPDATE books SET audio_file = ?, audio_name = ?, audio_start = ?, audio_end = ?, audio_loop = ? WHERE id = ?`

// writeDefault answers with the song, or null when there is none.
func writeDefault(w http.ResponseWriter, s Song) {
	if s.AudioFile == "" {
		writeJSON(w, 200, nil)
		return
	}
	writeJSON(w, 200, s)
}

func (a *App) handleGetDefault(w http.ResponseWriter, r *http.Request) {
	s, err := defaultSong(a.db, r.PathValue("book"))
	if err != nil {
		serverError(w, err)
		return
	}
	writeDefault(w, s)
}

func (a *App) handleSetDefault(w http.ResponseWriter, r *http.Request) {
	old, err := defaultSong(a.db, r.PathValue("book"))
	if err != nil {
		serverError(w, err)
		return
	}
	s, ok := a.receiveSong(w, r)
	if !ok {
		return
	}
	if _, err := a.db.Exec(replaceDefault, s.AudioFile, s.AudioName, s.AudioStart, s.AudioEnd, s.AudioLoop, r.PathValue("book")); err != nil {
		a.deleteFile(s.AudioFile)
		serverError(w, err)
		return
	}
	a.deleteFile(old.AudioFile)
	writeDefault(w, s)
}

func (a *App) handleDefaultRange(w http.ResponseWriter, r *http.Request) {
	in, ok := readRange(w, r)
	if !ok {
		return
	}
	if _, err := a.db.Exec(`UPDATE books SET audio_start = ?, audio_end = ?, audio_loop = ? WHERE id = ?`, in.Start, in.End, in.Loop, r.PathValue("book")); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleRemoveDefault(w http.ResponseWriter, r *http.Request) {
	old, err := defaultSong(a.db, r.PathValue("book"))
	if err != nil {
		serverError(w, err)
		return
	}
	if _, err := a.db.Exec(replaceDefault, "", "", 0, 0, true, r.PathValue("book")); err != nil {
		serverError(w, err)
		return
	}
	a.deleteFile(old.AudioFile)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleMakeDefault moves the page's song to the default. The page goes on playing it, now as the default.
func (a *App) handleMakeDefault(w http.ResponseWriter, r *http.Request) {
	tx, err := a.db.Begin()
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	id := r.PathValue("id")
	var book int64
	var s, old Song
	err = tx.QueryRow(`SELECT book_id, audio_file, audio_name, audio_start, audio_end, audio_loop FROM pages WHERE id = ? AND audio_file <> ''`, id).
		Scan(&book, &s.AudioFile, &s.AudioName, &s.AudioStart, &s.AudioEnd, &s.AudioLoop)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "Esta página não tem música.")
		return
	}
	if err == nil {
		old, err = defaultSong(tx, book)
	}
	if err == nil {
		_, err = tx.Exec(replaceDefault, s.AudioFile, s.AudioName, s.AudioStart, s.AudioEnd, s.AudioLoop, book)
	}
	if err == nil {
		_, err = tx.Exec(`UPDATE pages SET audio_file = '', audio_name = '', audio_start = 0, audio_end = 0, audio_loop = 1, song_ends = 1, song_last = 0 WHERE id = ?`, id)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		serverError(w, err)
		return
	}
	a.deleteFile(old.AudioFile)
	writeDefault(w, s)
}
