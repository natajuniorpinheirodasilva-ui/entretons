package main

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
)

const maxImportBytes = 100 << 20

// importError carries a message meant for the person importing.
type importError string

func (e importError) Error() string { return string(e) }

const (
	errUnsupported = importError("Formato não aceito. Use docx, doc, pdf, odt, rtf, epub, txt, md ou html.")
	errProtected   = importError("Este arquivo tem senha. Tire a senha e importe de novo.")
	errBroken      = importError("Não deu para ler este arquivo. Ele pode estar corrompido.")
)

// receiveDocument reads the uploaded document, answering the request itself when it cannot.
func receiveDocument(w http.ResponseWriter, r *http.Request) (name string, paras []para, paper *Format, ok bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)
	src, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, 400, "Não deu para ler o arquivo (limite de 100 MB).")
		return "", nil, nil, false
	}
	defer r.MultipartForm.RemoveAll()
	defer src.Close()
	data, err := io.ReadAll(src)
	if err != nil {
		serverError(w, err)
		return "", nil, nil, false
	}
	paras, paper, err = readDocument(header.Filename, data)
	if err != nil {
		log.Printf("import: %v", err)
		var shown importError
		if !errors.As(err, &shown) {
			shown = errBroken
		}
		writeError(w, 422, string(shown))
		return "", nil, nil, false
	}
	if !slices.ContainsFunc(paras, func(p para) bool { return strings.TrimSpace(p.text) != "" }) {
		writeError(w, 422, "Este arquivo não tem texto. Se for um PDF escaneado, as páginas são imagens e não dá para importar.")
		return "", nil, nil, false
	}
	return header.Filename, paras, paper, true
}

// handleImport turns a document into pages at the end of the book.
// A book that is still blank is replaced instead, so the story starts on page 1.
func (a *App) handleImport(w http.ResponseWriter, r *http.Request) {
	_, paras, paper, ok := receiveDocument(w, r)
	if !ok {
		return
	}
	added, replaced, err := a.appendPages(r.PathValue("book"), paras, paper)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"added": added, "replaced": replaced})
}

// draftsFor cuts the document in pages. A nil format is for a book without one.
func draftsFor(paras []para, book, paper *Format) []draft {
	if book == nil {
		if paper != nil {
			paras = plain(paras)
		}
		return paginate(paras)
	}
	if paper == nil { // the source says nothing about paper: it takes that of the book
		for i := range paras {
			p := &paras[i]
			p.format = &paraFormat{size: book.Size, font: book.Font, line: book.Line, exact: book.Exact, align: book.Align,
				indent: book.Indent, before: book.Before, after: book.After}
			if p.title || p.subtitle {
				p.format.size = math.Round(book.Size * 1.5)
			}
			for j := range p.styles {
				p.styles[j] = p.styles[j].withSize(p.format.size).withFont(book.Font)
			}
			if p.title {
				p.newPage = true
			}
		}
		return estimated(paras, book)
	}
	if paper.Fixed {
		return original(paras, book)
	}
	return estimated(paras, book)
}

func (a *App) appendPages(book string, paras []para, paper *Format) (added []Page, replaced bool, err error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	var written int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM pages WHERE book_id = ? AND deleted = 0 AND (TRIM(text) <> '' OR audio_file <> '')`, book).Scan(&written); err != nil {
		return nil, false, err
	}
	if written == 0 {
		if _, err := tx.Exec(`UPDATE pages SET deleted = unixepoch() WHERE book_id = ? AND deleted = 0`, book); err != nil {
			return nil, false, err
		}
		if paper != nil {
			if _, err := tx.Exec(`UPDATE books SET format = ?1, file_format = ?1 WHERE id = ?2`, formatJSON(paper), book); err != nil {
				return nil, false, err
			}
		}
	}
	var text string
	if err := tx.QueryRow(`SELECT format FROM books WHERE id = ?`, book).Scan(&text); err != nil {
		return nil, false, err
	}
	format, err := parseFormat(text)
	if err != nil {
		return nil, false, err
	}
	if added, err = insertPages(tx, book, draftsFor(paras, format, paper)); err != nil {
		return nil, false, err
	}
	return added, written == 0, tx.Commit()
}

func insertPages(tx *sql.Tx, book any, drafts []draft) (added []Page, err error) {
	for _, d := range drafts {
		res, err := tx.Exec(`INSERT INTO pages (book_id, html, text, position)
			SELECT ?1, ?2, ?3, COALESCE(MAX(position), 0) + 1 FROM pages WHERE book_id = ?1`, book, d.html, d.text)
		if err != nil {
			return nil, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		added = append(added, Page{ID: id, HTML: d.html, Text: d.text, Song: Song{AudioLoop: true}})
	}
	return added, nil
}

// readDocument goes by content first: files are often saved with the wrong extension (an RTF named .doc).
// The format is nil when the document says nothing about paper.
func readDocument(name string, data []byte) (paras []para, paper *Format, err error) {
	defer func() {
		if p := recover(); p != nil { // a malformed file must not take the request down
			paras, paper, err = nil, nil, fmt.Errorf("reading %s: %v", filepath.Ext(name), p)
		}
	}()
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		return readZipped(data)
	case bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")):
		return readPDF(data)
	case bytes.HasPrefix(data, []byte("{\\rtf")):
		return withoutPaper(readRTF(data))
	case bytes.HasPrefix(data, []byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1")):
		return withoutPaper(readDOC(data))
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".txt":
		return readText(data, false), nil, nil
	case ".md", ".markdown":
		return readText(data, true), nil, nil
	case ".html", ".htm":
		b := &builder{}
		err := readHTML(b, bytes.NewReader(data), "text/html", readStyleTags(data))
		return b.done(), nil, err
	case ".docx", ".doc", ".pdf", ".odt", ".rtf", ".epub":
		return nil, nil, errBroken // the content is not what the name says
	}
	return nil, nil, errUnsupported
}

func withoutPaper(paras []para, err error) ([]para, *Format, error) { return paras, nil, err }
