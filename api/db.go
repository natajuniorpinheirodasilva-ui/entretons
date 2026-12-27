package main

import (
	"database/sql"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS books (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL DEFAULT '',
	touched INTEGER NOT NULL DEFAULT 0, -- when it was last written, in milliseconds
	deleted INTEGER NOT NULL DEFAULT 0, -- when it was deleted, in seconds: see purge
	-- The default song: it plays on pages where nothing else does.
	audio_file TEXT NOT NULL DEFAULT '',
	audio_name TEXT NOT NULL DEFAULT '',
	audio_start REAL NOT NULL DEFAULT 0,
	audio_end REAL NOT NULL DEFAULT 0,
	audio_loop INTEGER NOT NULL DEFAULT 1
);
-- Sound effects, shared by all books. The text of a page says where each one plays: see richtext.go.
CREATE TABLE IF NOT EXISTS sounds (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	audio_file TEXT NOT NULL,
	volume REAL NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS pages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	text TEXT NOT NULL DEFAULT '',
	audio_file TEXT NOT NULL DEFAULT '',
	audio_name TEXT NOT NULL DEFAULT ''
);
`

// Needs the columns added by addColumns.
const afterColumns = `
CREATE INDEX IF NOT EXISTS pages_of_book ON pages (book_id, position);
UPDATE pages SET position = id WHERE position = 0;
CREATE TRIGGER IF NOT EXISTS page_added AFTER INSERT ON pages BEGIN
	UPDATE books SET touched = CAST(unixepoch('subsec') * 1000 AS INTEGER) WHERE id = NEW.book_id;
END;
CREATE TRIGGER IF NOT EXISTS page_written AFTER UPDATE OF html ON pages BEGIN
	UPDATE books SET touched = CAST(unixepoch('subsec') * 1000 AS INTEGER) WHERE id = NEW.book_id;
END;
`

func openDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := prepare(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func prepare(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(schema); err != nil {
		return err
	}
	if err := addColumns(tx, "pages", laterColumns); err != nil {
		return err
	}
	if err := addColumns(tx, "books", laterBookColumns); err != nil {
		return err
	}
	if _, err := tx.Exec(afterColumns); err != nil {
		return err
	}
	if err := adoptSingleBook(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Columns that came after the first version, added to files created before them.
var laterColumns = []column{
	{"html", "TEXT NOT NULL DEFAULT ''"},    // formatted text, empty on pages saved before there was formatting
	{"chapter", "TEXT NOT NULL DEFAULT ''"}, // name of the chapter that starts on this page
	{"audio_start", "REAL NOT NULL DEFAULT 0"},
	{"audio_end", "REAL NOT NULL DEFAULT 0"}, // 0: until the song ends
	{"audio_loop", "INTEGER NOT NULL DEFAULT 1"},
	{"silent", "INTEGER NOT NULL DEFAULT 0"},    // no music on this page only
	{"song_ends", "INTEGER NOT NULL DEFAULT 0"}, // the song of the pages before stops here
	{"song_last", "INTEGER NOT NULL DEFAULT 0"}, // the song playing here stops after this page
	{"book_id", "INTEGER NOT NULL DEFAULT 1"},   // from when there was one book: see adoptSingleBook
	{"position", "INTEGER NOT NULL DEFAULT 0"},  // order in the book
	{"deleted", "INTEGER NOT NULL DEFAULT 0"},   // when it was deleted, in seconds: see purge
}

var laterBookColumns = []column{
	{"cover", "BLOB"},                           // image chosen for the cover
	{"cover_at", "INTEGER NOT NULL DEFAULT 0"},  // when it was chosen, in milliseconds; 0 for none
	{"format", "TEXT NOT NULL DEFAULT ''"},      // how the pages look, as JSON: see Format
	{"file_format", "TEXT NOT NULL DEFAULT ''"}, // the same, as it came from the imported file
}

type column struct{ name, definition string }

func addColumns(tx *sql.Tx, table string, columns []column) error {
	for _, c := range columns {
		var exists bool
		if err := tx.QueryRow(`SELECT COUNT(*) > 0 FROM pragma_table_info(?) WHERE name = ?`, table, c.name).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := tx.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + c.name + ` ` + c.definition); err != nil {
			return err
		}
	}
	return nil
}

// adoptSingleBook turns the pages from before there was a library into its first book. Its title and
// default song were in tables of their own.
func adoptSingleBook(tx *sql.Tx) error {
	if _, err := tx.Exec(`INSERT INTO books (id, touched) SELECT 1, CAST(unixepoch('subsec') * 1000 AS INTEGER)
		WHERE EXISTS (SELECT 1 FROM pages) AND NOT EXISTS (SELECT 1 FROM books)`); err != nil {
		return err
	}
	for _, old := range []struct{ table, move string }{
		{"book", `UPDATE books SET title = (SELECT title FROM book) WHERE id = 1 AND EXISTS (SELECT 1 FROM book)`},
		{"default_song", `UPDATE books SET (audio_file, audio_name, audio_start, audio_end, audio_loop) =
			(SELECT audio_file, audio_name, audio_start, audio_end, audio_loop FROM default_song)
			WHERE id = 1 AND EXISTS (SELECT 1 FROM default_song)`},
	} {
		var exists bool
		if err := tx.QueryRow(`SELECT COUNT(*) > 0 FROM sqlite_master WHERE type = 'table' AND name = ?`, old.table).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			continue
		}
		if _, err := tx.Exec(old.move + `; DROP TABLE ` + old.table); err != nil {
			return err
		}
	}
	return nil
}
