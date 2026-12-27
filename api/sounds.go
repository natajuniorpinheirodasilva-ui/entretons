package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
)

// Sound is a sound effect, which plays at the words it was put on.
type Sound struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	AudioFile string  `json:"audioFile"`
	Volume    float64 `json:"volume"` // 0 to 1
}

func (a *App) handleListSounds(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(`SELECT id, name, audio_file, volume FROM sounds ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	sounds := []Sound{}
	for rows.Next() {
		var s Sound
		if err := rows.Scan(&s.ID, &s.Name, &s.AudioFile, &s.Volume); err != nil {
			serverError(w, err)
			return
		}
		sounds = append(sounds, s)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, sounds)
}

func (a *App) handleAddSound(w http.ResponseWriter, r *http.Request) {
	song, ok := a.receiveSong(w, r)
	if !ok {
		return
	}
	s := Sound{Name: strings.TrimSuffix(song.AudioName, filepath.Ext(song.AudioName)), AudioFile: song.AudioFile, Volume: 1}
	res, err := a.db.Exec(`INSERT INTO sounds (name, audio_file) VALUES (?, ?)`, s.Name, s.AudioFile)
	if err == nil {
		s.ID, err = res.LastInsertId()
	}
	if err != nil {
		a.deleteFile(s.AudioFile)
		serverError(w, err)
		return
	}
	writeJSON(w, 201, s)
}

func (a *App) handleSetSoundVolume(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Volume float64 `json:"volume"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil || in.Volume < 0 || in.Volume > 1 {
		writeError(w, 400, "Volume inválido.")
		return
	}
	if _, err := a.db.Exec(`UPDATE sounds SET volume = ? WHERE id = ?`, in.Volume, r.PathValue("id")); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, done)
}

// handleDeleteSound leaves the marks in the text, which then play nothing.
func (a *App) handleDeleteSound(w http.ResponseWriter, r *http.Request) {
	var file string
	if err := a.db.QueryRow(`DELETE FROM sounds WHERE id = ? RETURNING audio_file`, r.PathValue("id")).Scan(&file); err != nil {
		writeError(w, 404, "Som não encontrado.")
		return
	}
	a.deleteFile(file)
	writeJSON(w, 200, done)
}
