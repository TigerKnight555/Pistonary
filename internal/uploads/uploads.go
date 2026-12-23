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
	"runtime"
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
	if err := syncDir(string(d)); err != nil {
		os.Remove(path)
		return "", err
	}
	return name, nil
}

// syncDir sichert das Umbenennen. Windows kann Ordner nicht synchronisieren.
func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Sync(); err != nil && runtime.GOOS != "windows" {
		return err
	}
	return nil
}

// Remove löscht Dateien. Fehler werden nur geloggt: der Datensatz ist schon
// weg, Reste verschiebt Sweep beim nächsten Start in den Papierkorb.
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

const (
	trashDir = ".trash"
	trashFor = 90 * 24 * time.Hour
)

// Sweep räumt beim Start auf, ohne etwas sofort zu löschen: Eigene Dateien ohne
// Datensatz, die älter als minAge sind (jüngere gehören vielleicht zu einem
// laufenden Speichern), wandern in den Papierkorb und werden dort erst nach 90
// Tagen gelöscht. Verweist ein Datensatz auf eine Datei im Papierkorb (etwa nach
// dem Zurückspielen einer Sicherung), kommt sie zurück. Die Zahl nennt die
// verschobenen Dateien.
func (d Dir) Sweep(ctx context.Context, db *sql.DB, minAge time.Duration) (int, error) {
	// Belege ohne Termin entstehen nur, wenn eine ältere Programmversion einen
	// Termin löscht (ON DELETE SET NULL); sie sind nirgends mehr erreichbar.
	if _, err := db.ExecContext(ctx,
		`DELETE FROM attachments WHERE visit_id IS NULL AND kind IN ('invoice', 'photo')`); err != nil {
		return 0, err
	}
	if _, err := os.Stat(string(d)); errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	known, err := fileNames(ctx, db)
	if err != nil {
		return 0, err
	}
	trash := filepath.Join(string(d), trashDir)
	if err := d.restore(trash, known); err != nil {
		return 0, err
	}
	entries, err := os.ReadDir(string(d))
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
		if err := os.MkdirAll(trash, 0o700); err != nil {
			return n, err
		}
		// Der Zeitstempel zählt ab dem Verschieben. Er wird vorher gesetzt, damit
		// die Datei nie mit altem Stand im Papierkorb liegt.
		from, now := filepath.Join(string(d), e.Name()), time.Now()
		err = os.Chtimes(from, now, now)
		if err == nil {
			err = os.Rename(from, filepath.Join(trash, e.Name()))
		}
		if err != nil {
			log.Printf("Upload %q in den Papierkorb verschieben: %v", e.Name(), err)
			continue
		}
		n++
	}
	return n, emptyTrash(trash)
}

// restore holt Dateien zurück, auf die wieder ein Datensatz verweist.
func (d Dir) restore(trash string, known map[string]bool) error {
	for name := range known {
		path, err := d.Path(name)
		if err != nil {
			continue
		}
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err = os.Rename(filepath.Join(trash, name), path)
		if err == nil {
			log.Printf("Upload %q aus dem Papierkorb zurückgeholt", name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// emptyTrash löscht eigene Dateien, die seit mehr als 90 Tagen im Papierkorb sind.
func emptyTrash(trash string) error {
	entries, err := os.ReadDir(trash)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || !ownName.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < trashFor {
			continue
		}
		if err := os.Remove(filepath.Join(trash, e.Name())); err != nil {
			log.Printf("Upload %q endgültig löschen: %v", e.Name(), err)
		}
	}
	return nil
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
