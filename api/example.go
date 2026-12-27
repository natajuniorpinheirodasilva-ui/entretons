package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// example is the book in the "exemplo" folder: livro.json, and the files it names.
type example struct {
	Title      string       `json:"title"`
	Cover      string       `json:"cover"`
	Format     *Format      `json:"format"`
	FileFormat *Format      `json:"fileFormat"`
	Song       *exampleSong `json:"song"` // the default one
	Sounds     []struct {
		ID     int     `json:"id"` // what data-sound says in the pages
		Name   string  `json:"name"`
		File   string  `json:"file"`
		Volume float64 `json:"volume"`
	} `json:"sounds"`
	Pages []struct {
		HTML     string       `json:"html"`
		Chapter  string       `json:"chapter"`
		Song     *exampleSong `json:"song"`
		Silent   bool         `json:"silent"`
		SongEnds bool         `json:"songEnds"`
	} `json:"pages"`
}

type exampleSong struct {
	File  string  `json:"file"`
	Name  string  `json:"name"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Loop  bool    `json:"loop"`
}

var soundMark = regexp.MustCompile(`data-sound="(\d+)"`)

// addExample puts the example on the shelf the first time the program opens. Who deletes it does not
// get it back: it is only added when there has never been a book.
func (a *App) addExample(dir string) error {
	var used bool
	if err := a.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'books' AND seq > 0)`).Scan(&used); err != nil || used {
		return err
	}
	data, err := os.ReadFile(filepath.Join(dir, "livro.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var ex example
	if err := json.Unmarshal(data, &ex); err != nil {
		return err
	}
	cover, err := os.ReadFile(filepath.Join(dir, ex.Cover))
	if err != nil {
		return err
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() // audio copied before a failure goes with removeUnusedAudio

	res, err := tx.Exec(`INSERT INTO books (title, touched, cover, cover_at, format, file_format) VALUES (?, ?, ?, ?, ?, ?)`,
		ex.Title, time.Now().UnixMilli(), cover, time.Now().UnixMilli(), formatJSON(ex.Format), formatJSON(ex.FileFormat))
	if err != nil {
		return err
	}
	book, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if err := a.addExampleSong(tx, dir, "books", book, ex.Song); err != nil {
		return err
	}

	sounds := map[string]string{} // id in the file: id here
	for _, s := range ex.Sounds {
		file, err := a.copyAudio(filepath.Join(dir, s.File))
		if err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT INTO sounds (name, audio_file, volume) VALUES (?, ?, ?)`, s.Name, file, s.Volume)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		sounds[strconv.Itoa(s.ID)] = strconv.FormatInt(id, 10)
	}

	for i, p := range ex.Pages {
		marked := soundMark.ReplaceAllStringFunc(p.HTML, func(mark string) string {
			return fmt.Sprintf(`data-sound="%s"`, sounds[soundMark.FindStringSubmatch(mark)[1]])
		})
		clean, plain, err := cleanHTML(marked)
		if err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT INTO pages (book_id, position, html, text, chapter, silent, song_ends) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			book, i+1, clean, plain, p.Chapter, p.Silent, p.SongEnds)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := a.addExampleSong(tx, dir, "pages", id, p.Song); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// addExampleSong gives each page its own copy of the file, as an upload does: changing one deletes only that.
func (a *App) addExampleSong(tx *sql.Tx, dir, table string, id int64, song *exampleSong) error {
	if song == nil {
		return nil
	}
	file, err := a.copyAudio(filepath.Join(dir, song.File))
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE `+table+` SET audio_file = ?, audio_name = ?, audio_start = ?, audio_end = ?, audio_loop = ? WHERE id = ?`,
		file, song.Name, song.Start, song.End, song.Loop, id)
	return err
}

func (a *App) copyAudio(path string) (string, error) {
	src, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer src.Close()
	name := rand.Text() + filepath.Ext(path)
	return name, a.saveFile(name, src)
}
