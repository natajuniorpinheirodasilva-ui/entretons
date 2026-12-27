package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
)

// This file changes which pages a book has, and in what order.

// change runs fn in a transaction after reading the request into in, and answers with what fn returns.
func (a *App) change(w http.ResponseWriter, r *http.Request, in any, fn func(*sql.Tx) (any, error)) {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(in); err != nil {
		writeError(w, 400, "Pedido inválido.")
		return
	}
	tx, err := a.db.Begin()
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	out, err := fn(tx)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, out)
}

var done = map[string]bool{"ok": true}

// order lists the pages of a book. Deleted ones keep their place among the others, to come back to.
func order(tx *sql.Tx, book string) (ids []int64, err error) {
	rows, err := tx.Query(`SELECT id FROM pages WHERE book_id = ? ORDER BY position, id`, book)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// place puts pages, from this or another book, before the given page, or at the end when it is 0.
func place(tx *sql.Tx, book string, ids []int64, before int64) error {
	all, err := order(tx, book)
	if err != nil {
		return err
	}
	all = slices.DeleteFunc(all, func(id int64) bool { return slices.Contains(ids, id) })
	at := slices.Index(all, before)
	if at < 0 {
		at = len(all)
	}
	for i, id := range slices.Insert(all, at, ids...) {
		if _, err := tx.Exec(`UPDATE pages SET book_id = ?, position = ? WHERE id = ?`, book, i+1, id); err != nil {
			return err
		}
	}
	return nil
}

// handleCreatePage adds a page, blank or with a chapter title, before another or at the end.
func (a *App) handleCreatePage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Before int64  `json:"before"`
		HTML   string `json:"html"`
	}
	book := r.PathValue("book")
	a.change(w, r, &in, func(tx *sql.Tx) (any, error) {
		clean, plain, err := cleanHTML(in.HTML)
		if err != nil {
			return nil, err
		}
		added, err := insertPages(tx, book, []draft{{clean, plain}})
		if err != nil {
			return nil, err
		}
		return added[0], place(tx, book, []int64{added[0].ID}, in.Before)
	})
}

func (a *App) handleMovePages(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs    []int64 `json:"ids"`
		Before int64   `json:"before"`
	}
	a.change(w, r, &in, func(tx *sql.Tx) (any, error) {
		return done, place(tx, r.PathValue("book"), in.IDs, in.Before)
	})
}

// handleDeletePages hides the pages until purge. The song of a deleted page goes on in the pages
// after it that were already playing it.
func (a *App) handleDeletePages(w http.ResponseWriter, r *http.Request) {
	a.setDeleted(w, r, true)
}

func (a *App) handleRestorePages(w http.ResponseWriter, r *http.Request) {
	a.setDeleted(w, r, false)
}

func (a *App) setDeleted(w http.ResponseWriter, r *http.Request, deleted bool) {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	book := r.PathValue("book")
	a.change(w, r, &in, func(tx *sql.Tx) (any, error) {
		all, err := order(tx, book)
		if err != nil {
			return nil, err
		}
		ids := slices.DeleteFunc(all, func(id int64) bool { return !slices.Contains(in.IDs, id) }) // in book order
		if !deleted {
			for _, id := range ids {
				if _, err := tx.Exec(`UPDATE pages SET deleted = 0 WHERE id = ?`, id); err != nil {
					return nil, err
				}
			}
			slices.Reverse(ids)
		}
		for _, id := range ids {
			if deleted {
				if _, err := tx.Exec(`UPDATE pages SET deleted = unixepoch() WHERE id = ?`, id); err != nil {
					return nil, err
				}
			}
			if err := passSong(tx, id, deleted); err != nil {
				return nil, err
			}
		}
		return done, nil
	})
}

// passSong copies the song of a page to the one after it, unless it was to stop there, or takes the copy back.
func passSong(tx *sql.Tx, id int64, give bool) error {
	const next = ` WHERE id = (SELECT id FROM pages WHERE deleted = 0 AND book_id = (SELECT book_id FROM pages WHERE id = ?1)
		AND position > (SELECT position FROM pages WHERE id = ?1) ORDER BY position LIMIT 1)`
	query := `UPDATE pages SET audio_file = '', audio_name = '', audio_start = 0, audio_end = 0, audio_loop = 1` + next +
		` AND audio_file <> '' AND audio_file = (SELECT audio_file FROM pages WHERE id = ?1)`
	if give {
		query = `UPDATE pages SET (audio_file, audio_name, audio_start, audio_end, audio_loop) =
			(SELECT audio_file, audio_name, audio_start, audio_end, audio_loop FROM pages WHERE id = ?1)` + next +
			` AND audio_file = '' AND song_ends = 0 AND EXISTS (SELECT 1 FROM pages WHERE id = ?1 AND audio_file <> '' AND song_last = 0)`
	}
	_, err := tx.Exec(query, id)
	return err
}
