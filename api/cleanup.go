package main

import (
	"os"
	"regexp"
)

// purge forgets what was deleted more than 30 days ago. Its songs go with removeUnusedAudio.
func (a *App) purge() error {
	_, err := a.db.Exec(`
		DELETE FROM pages WHERE deleted > 0 AND deleted < unixepoch() - 30 * 86400
			OR book_id IN (SELECT id FROM books WHERE deleted > 0 AND deleted < unixepoch() - 30 * 86400);
		DELETE FROM books WHERE deleted > 0 AND deleted < unixepoch() - 30 * 86400;`)
	return err
}

// Names produced by handleSetAudio; anything else in the folder is not ours to delete.
var generatedName = regexp.MustCompile(`^[A-Z2-7]{26}\.[a-z0-9]+$`)

// removeUnusedAudio deletes audio that no page, book or sound effect uses. Windows refuses to delete a file that is
// still being streamed, so replacing a song while it plays leaves the old one behind until here.
func (a *App) removeUnusedAudio() error {
	rows, err := a.db.Query(`SELECT audio_file FROM pages WHERE audio_file <> '' UNION SELECT audio_file FROM books UNION SELECT audio_file FROM sounds`)
	if err != nil {
		return err
	}
	defer rows.Close()
	used := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		used[name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	files, err := os.ReadDir(a.audioDir)
	if err != nil {
		return err
	}
	for _, f := range files {
		if generatedName.MatchString(f.Name()) && !used[f.Name()] {
			a.deleteFile(f.Name())
		}
	}
	return nil
}
