package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

type Book struct {
	ID         int64   `json:"id"`
	Title      string  `json:"title"`
	Touched    int64   `json:"touched"` // when it was last written, in milliseconds
	Letters    int     `json:"letters"` // how much text it has
	HasMusic   bool    `json:"hasMusic"`
	CoverAt    int64   `json:"coverAt"`    // when its cover image was chosen, 0 for none
	Format     *Format `json:"format"`     // nil when nobody said how its pages look
	FileFormat *Format `json:"fileFormat"` // the one of the file it was imported from
}

const selectBooks = `SELECT id, title, touched,
	(SELECT COALESCE(SUM(LENGTH(text)), 0) FROM pages WHERE book_id = books.id AND deleted = 0),
	audio_file <> '' OR EXISTS (SELECT 1 FROM pages WHERE book_id = books.id AND deleted = 0 AND audio_file <> ''),
	cover_at, format, file_format
	FROM books WHERE `

func (b *Book) scan(row interface{ Scan(...any) error }) error {
	var format, file string
	err := row.Scan(&b.ID, &b.Title, &b.Touched, &b.Letters, &b.HasMusic, &b.CoverAt, &format, &file)
	if err != nil {
		return err
	}
	if b.Format, err = parseFormat(format); err == nil {
		b.FileFormat, err = parseFormat(file)
	}
	return err
}

// handleListBooks lists the library, or with ?deleted=1 the books that can still come back.
func (a *App) handleListBooks(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(selectBooks+`(deleted > 0) = ? ORDER BY deleted DESC, touched DESC, id DESC`, r.URL.Query().Get("deleted") == "1")
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	books := []Book{}
	for rows.Next() {
		var b Book
		if err := b.scan(rows); err != nil {
			serverError(w, err)
			return
		}
		books = append(books, b)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, books)
}

func (a *App) writeBook(w http.ResponseWriter, code int, id any) {
	var b Book
	err := b.scan(a.db.QueryRow(selectBooks+`deleted = 0 AND id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "Livro não encontrado.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, code, b)
}

func (a *App) handleGetBook(w http.ResponseWriter, r *http.Request) {
	a.writeBook(w, 200, r.PathValue("book"))
}

func readTitle(w http.ResponseWriter, r *http.Request) (title string, ok bool) {
	var in struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeError(w, 400, "Título inválido.")
		return "", false
	}
	return strings.TrimSpace(in.Title), true
}

// handleCreateBook starts a book with one blank page.
func (a *App) handleCreateBook(w http.ResponseWriter, r *http.Request) {
	title, ok := readTitle(w, r)
	if !ok {
		return
	}
	id, err := a.createBook(title, []draft{{}}, nil)
	if err != nil {
		serverError(w, err)
		return
	}
	a.writeBook(w, 201, id)
}

// handleImportBook turns a document into a new book, named after the file.
func (a *App) handleImportBook(w http.ResponseWriter, r *http.Request) {
	name, paras, paper, ok := receiveDocument(w, r)
	if !ok {
		return
	}
	title := strings.TrimSuffix(name, filepath.Ext(name))
	id, err := a.createBook(strings.Join(strings.Fields(strings.ReplaceAll(title, "_", " ")), " "), draftsFor(paras, paper, paper), paper)
	if err != nil {
		serverError(w, err)
		return
	}
	a.writeBook(w, 201, id)
}

func (a *App) createBook(title string, drafts []draft, paper *Format) (int64, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO books (title, format, file_format) VALUES (?1, ?2, ?2)`, title, formatJSON(paper))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := insertPages(tx, id, drafts); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (a *App) handleRenameBook(w http.ResponseWriter, r *http.Request) {
	title, ok := readTitle(w, r)
	if !ok {
		return
	}
	if _, err := a.db.Exec(`UPDATE books SET title = ? WHERE id = ?`, title, r.PathValue("book")); err != nil {
		serverError(w, err)
		return
	}
	a.writeBook(w, 200, r.PathValue("book"))
}

// handleDeleteBook hides the book until purge, so that it can be brought back.
func (a *App) handleDeleteBook(w http.ResponseWriter, r *http.Request) {
	if _, err := a.db.Exec(`UPDATE books SET deleted = unixepoch() WHERE id = ?`, r.PathValue("book")); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleRestoreBook(w http.ResponseWriter, r *http.Request) {
	if _, err := a.db.Exec(`UPDATE books SET deleted = 0 WHERE id = ?`, r.PathValue("book")); err != nil {
		serverError(w, err)
		return
	}
	a.writeBook(w, 200, r.PathValue("book"))
}

// handleEraseBook ends the wait of a deleted book: there is no way back from here.
func (a *App) handleEraseBook(w http.ResponseWriter, r *http.Request) {
	if _, err := a.db.Exec(`UPDATE books SET deleted = 1 WHERE id = ? AND deleted > 0`, r.PathValue("book")); err != nil {
		serverError(w, err)
		return
	}
	if err := errors.Join(a.purge(), a.removeUnusedAudio()); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

const maxCoverBytes = 5 << 20 // the browser sends it already reduced

func (a *App) handleSetCover(w http.ResponseWriter, r *http.Request) {
	image, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCoverBytes))
	if err != nil {
		writeError(w, 413, "A imagem é grande demais.")
		return
	}
	switch http.DetectContentType(image) {
	case "image/jpeg", "image/png", "image/webp":
	default:
		writeError(w, 415, "Formato de imagem não aceito.")
		return
	}
	a.saveCover(w, r, image, time.Now().UnixMilli())
}

func (a *App) handleRemoveCover(w http.ResponseWriter, r *http.Request) { a.saveCover(w, r, nil, 0) }

func (a *App) saveCover(w http.ResponseWriter, r *http.Request, image []byte, at int64) {
	if _, err := a.db.Exec(`UPDATE books SET cover = ?, cover_at = ? WHERE id = ?`, image, at, r.PathValue("book")); err != nil {
		serverError(w, err)
		return
	}
	a.writeBook(w, 200, r.PathValue("book"))
}

func (a *App) handleGetCover(w http.ResponseWriter, r *http.Request) {
	var image []byte
	if err := a.db.QueryRow(`SELECT cover FROM books WHERE id = ?`, r.PathValue("book")).Scan(&image); err != nil || len(image) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(image))
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // the address has the time it was chosen
	w.Write(image)
}

// ofBook answers 404 instead of running next when the book does not exist.
func (a *App) ofBook(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var exists bool
		if err := a.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM books WHERE id = ? AND deleted = 0)`, r.PathValue("book")).Scan(&exists); err != nil {
			serverError(w, err)
			return
		}
		if !exists {
			writeError(w, 404, "Livro não encontrado.")
			return
		}
		next(w, r)
	}
}
