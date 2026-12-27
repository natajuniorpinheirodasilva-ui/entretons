package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxAudioBytes = 200 << 20
	maxTextBytes  = 5 << 20
)

// Accepted formats. The type is set explicitly because Windows' MIME registry is unreliable.
var audioTypes = map[string]string{
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg", ".opus": "audio/ogg",
	".m4a": "audio/mp4", ".aac": "audio/aac", ".flac": "audio/flac", ".webm": "audio/webm",
}

type Page struct {
	ID      int64  `json:"id"`
	HTML    string `json:"html"` // see richtext.go
	Text    string `json:"text"` // the same without formatting
	Chapter string `json:"chapter"`
	Song
	Silent   bool `json:"silent"`   // no music on this page only
	SongEnds bool `json:"songEnds"` // the song of the pages before stops here
	SongLast bool `json:"songLast"` // the song playing here stops after this page
}

type Song struct {
	AudioFile  string  `json:"audioFile"`
	AudioName  string  `json:"audioName"`
	AudioStart float64 `json:"audioStart"` // seconds
	AudioEnd   float64 `json:"audioEnd"`   // seconds, 0: until the song ends
	AudioLoop  bool    `json:"audioLoop"`
}

func (a *App) handleListPages(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(`SELECT id, html, text, chapter, audio_file, audio_name, audio_start, audio_end, audio_loop, silent, song_ends, song_last
		FROM pages WHERE book_id = ? AND deleted = 0 ORDER BY position, id`, r.PathValue("book"))
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	pages := []Page{}
	for rows.Next() {
		var p Page
		if err := rows.Scan(&p.ID, &p.HTML, &p.Text, &p.Chapter, &p.AudioFile, &p.AudioName, &p.AudioStart, &p.AudioEnd, &p.AudioLoop, &p.Silent, &p.SongEnds, &p.SongLast); err != nil {
			serverError(w, err)
			return
		}
		if p.HTML == "" {
			p.HTML = textToHTML(p.Text, p.Chapter)
		}
		pages = append(pages, p)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, pages)
}

func (a *App) handleSaveText(w http.ResponseWriter, r *http.Request) {
	var in struct {
		HTML string `json:"html"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTextBytes)).Decode(&in); err != nil {
		writeError(w, 400, "Texto inválido ou grande demais.")
		return
	}
	clean, plain, err := cleanHTML(in.HTML)
	if err != nil {
		writeError(w, 400, "Texto inválido.")
		return
	}
	a.updatePage(w, `UPDATE pages SET html = ?, text = ? WHERE id = ?`, clean, plain, r.PathValue("id"))
}

// handleSetChapter starts a chapter on the page, or joins it to the previous one when the title is empty.
func (a *App) handleSetChapter(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeError(w, 400, "Nome de capítulo inválido.")
		return
	}
	a.updatePage(w, `UPDATE pages SET chapter = ? WHERE id = ?`, strings.TrimSpace(in.Title), r.PathValue("id"))
}

// handleSetMusic turns the music off on the page, or ends a song before or after it.
func (a *App) handleSetMusic(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Silent   bool `json:"silent"`
		SongEnds bool `json:"songEnds"`
		SongLast bool `json:"songLast"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeError(w, 400, "Pedido inválido.")
		return
	}
	a.updatePage(w, `UPDATE pages SET silent = ?, song_ends = ?, song_last = ? WHERE id = ?`, in.Silent, in.SongEnds, in.SongLast, r.PathValue("id"))
}

// handleSetRange chooses which part of the page's song plays.
func (a *App) handleSetRange(w http.ResponseWriter, r *http.Request) {
	if in, ok := readRange(w, r); ok {
		a.updatePage(w, `UPDATE pages SET audio_start = ?, audio_end = ?, audio_loop = ? WHERE id = ?`,
			in.Start, in.End, in.Loop, r.PathValue("id"))
	}
}

type songRange struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Loop  bool    `json:"loop"`
}

func readRange(w http.ResponseWriter, r *http.Request) (in songRange, ok bool) {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in)
	if err != nil || in.Start < 0 || in.End != 0 && in.End <= in.Start {
		writeError(w, 400, "O fim precisa vir depois do início.")
		return in, false
	}
	return in, true
}

// updatePage runs an UPDATE of one page and answers the request.
func (a *App) updatePage(w http.ResponseWriter, query string, args ...any) {
	res, err := a.db.Exec(query, args...)
	if err != nil {
		serverError(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, 404, "Página não encontrada.")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleSetAudio(w http.ResponseWriter, r *http.Request) {
	old, ok := a.currentAudio(w, r)
	if !ok {
		return
	}
	song, ok := a.receiveSong(w, r)
	if !ok {
		return
	}
	// Where a song stops stays when it is replaced, but is not for a new one on a page that had none.
	if _, err := a.db.Exec(`UPDATE pages SET song_last = song_last AND audio_file <> '',
		audio_file = ?, audio_name = ?, audio_start = 0, audio_end = 0, audio_loop = 1 WHERE id = ?`,
		song.AudioFile, song.AudioName, r.PathValue("id")); err != nil {
		a.deleteFile(song.AudioFile)
		serverError(w, err)
		return
	}
	a.deleteFile(old)
	writeJSON(w, 200, song)
}

// receiveSong stores the uploaded audio file, answering the request itself when it cannot.
func (a *App) receiveSong(w http.ResponseWriter, r *http.Request) (Song, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAudioBytes)
	src, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, 400, "Não deu para ler o arquivo (limite de 200 MB).")
		return Song{}, false
	}
	defer r.MultipartForm.RemoveAll()
	defer src.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if audioTypes[ext] == "" {
		writeError(w, 415, "Formato não aceito. Use mp3, wav, ogg, opus, m4a, aac, flac ou webm.")
		return Song{}, false
	}
	file := rand.Text() + ext
	if err := a.saveFile(file, src); err != nil {
		a.deleteFile(file)
		serverError(w, err)
		return Song{}, false
	}
	return Song{AudioFile: file, AudioName: header.Filename, AudioLoop: true}, true
}

func (a *App) handleRemoveAudio(w http.ResponseWriter, r *http.Request) {
	old, ok := a.currentAudio(w, r)
	if !ok {
		return
	}
	if _, err := a.db.Exec(`UPDATE pages SET audio_file = '', audio_name = '', song_last = 0 WHERE id = ?`, r.PathValue("id")); err != nil {
		serverError(w, err)
		return
	}
	a.deleteFile(old)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleAudioFile(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("file"))
	contentType := audioTypes[filepath.Ext(name)]
	if contentType == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	http.ServeFile(w, r, filepath.Join(a.audioDir, name)) // handles Range, needed for looping and seeking
}

// currentAudio returns the page's audio file ("" if none), answering 404 when the page does not exist.
func (a *App) currentAudio(w http.ResponseWriter, r *http.Request) (string, bool) {
	var file string
	err := a.db.QueryRow(`SELECT audio_file FROM pages WHERE id = ?`, r.PathValue("id")).Scan(&file)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "Página não encontrada.")
		return "", false
	}
	if err != nil {
		serverError(w, err)
		return "", false
	}
	return file, true
}

func (a *App) saveFile(name string, src io.Reader) error {
	dst, err := os.Create(filepath.Join(a.audioDir, name))
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close())
}

// deleteFile removes a song nothing uses any more. Deleted pages count: they may come back.
func (a *App) deleteFile(name string) {
	if name == "" {
		return
	}
	var used bool
	err := a.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM pages WHERE audio_file = ?1) 
		OR EXISTS (SELECT 1 FROM books WHERE audio_file = ?1) OR EXISTS (SELECT 1 FROM sounds WHERE audio_file = ?1)`, name).Scan(&used)
	if err == nil && !used {
		err = os.Remove(filepath.Join(a.audioDir, name))
	}
	if err != nil {
		log.Printf("remove audio: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, detail string) {
	writeJSON(w, code, map[string]string{"detail": detail})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("error: %v", err)
	writeError(w, 500, "Erro interno.")
}
