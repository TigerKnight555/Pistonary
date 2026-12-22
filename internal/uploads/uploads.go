// Package uploads verwaltet die Dateien unter <Datenverzeichnis>/uploads. Die
// Namen vergibt immer der Server; Metadaten stehen in der Tabelle attachments.
package uploads

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// ownName erkennt ausschließlich selbst angelegte Dateien (auch liegen
// gebliebene Zwischendateien). Alles andere im Ordner bleibt unangetastet.
var ownName = regexp.MustCompile(`^[0-9a-f]{32}\.jpg(\.tmp)?$`)

// Dir ist der Upload-Ordner.
type Dir string

func In(dataDir string) Dir { return Dir(filepath.Join(dataDir, "uploads")) }

// Path liefert den Pfad zu einer gespeicherten Datei.
func (d Dir) Path(name string) (string, error) {
	if !ownName.MatchString(name) {
		return "", errors.New("ungültiger Dateiname in attachments")
	}
	return filepath.Join(string(d), name), nil
}

// Write speichert ein JPEG unter einem neuen Zufallsnamen. Die Datei erscheint
// erst vollständig unter ihrem Namen (Zwischendatei + Umbenennen).
func (d Dir) Write(data []byte) (string, error) {
	if d == "" {
		return "", errors.New("kein Upload-Ordner konfiguriert")
	}
	if err := os.MkdirAll(string(d), 0o700); err != nil {
		return "", err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	name := hex.EncodeToString(random[:]) + ".jpg"
	path := filepath.Join(string(d), name)
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return name, nil
}

// Remove löscht Dateien. Fehler werden nur geloggt: der Datensatz ist schon
// weg, Reste räumt Sweep beim nächsten Start ab.
func (d Dir) Remove(names ...string) {
	for _, name := range names {
		path, err := d.Path(name)
		if err == nil {
			err = os.Remove(path)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("Upload %q löschen: %v", name, err)
		}
	}
}

// Sweep löscht eigene Dateien, zu denen es keinen Datensatz gibt und die älter
// als minAge sind (jüngere gehören vielleicht zu einem laufenden Speichern).
func (d Dir) Sweep(ctx context.Context, db *sql.DB, minAge time.Duration) (int, error) {
	entries, err := os.ReadDir(string(d))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	known, err := fileNames(ctx, db)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		if !e.Type().IsRegular() || !ownName.MatchString(e.Name()) || known[e.Name()] {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < minAge {
			continue
		}
		d.Remove(e.Name())
		n++
	}
	return n, nil
}

func fileNames(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT file_name FROM attachments`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}
