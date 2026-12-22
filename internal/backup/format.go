// Package backup sichert Datenbank und Bilder in eine Zip-Datei, bewahrt die
// Sicherungen auf und spielt sie wieder ein.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
)

const (
	formatVersion = 1
	manifestName  = "manifest.json"
	dbName        = "pistonary.db"
	uploadsPrefix = "uploads/"

	stampLayout      = "20060102-150405"
	prefixBackup     = "pistonary-"
	prefixPreRestore = "pre-restore-"

	// tmpPrefix kennzeichnet eigene Zwischendateien, auch im zweiten Ziel.
	tmpPrefix = ".pistonary-tmp-"

	// keepSafety: so viele Sicherheitskopien je Art (vor Update, Import,
	// Wiederherstellung) bleiben liegen.
	keepSafety = 5
)

// Nur Dateien, die genau diesen Mustern entsprechen, werden angezeigt,
// ausgeliefert oder gelöscht.
var (
	backupName     = regexp.MustCompile(`^pistonary-(\d{8}-\d{6})\.zip$`)
	preRestoreName = regexp.MustCompile(`^pre-restore-(\d{8}-\d{6})\.zip$`)
	preUpdateName  = regexp.MustCompile(`^pre-update-[A-Za-z0-9._-]+-v\d+\.\d+\.\d+-(\d{8}-\d{6})\.db$`)
	preImportName  = regexp.MustCompile(`^pre-import-v1-(\d{8}-\d{6}(?:\.\d{3})?)\.db$`)
	imageName      = regexp.MustCompile(`^[0-9a-f]{32}\.jpg$`)
)

// downloadable: nur diese Namen nimmt die API an.
func downloadable(name string) bool {
	return backupName.MatchString(name) || preRestoreName.MatchString(name)
}

// Manifest beschreibt den Inhalt einer Sicherung.
type Manifest struct {
	Format        int       `json:"format"`
	AppVersion    string    `json:"appVersion"`
	Schema        int       `json:"schema"` // höchste Migrationsnummer
	CreatedAt     time.Time `json:"createdAt"`
	Counts        Counts    `json:"counts"`
	Files         []File    `json:"files"`
	MissingImages []string  `json:"missingImages,omitempty"`
}

type Counts struct {
	Users       int `json:"users"`
	Cars        int `json:"cars"`
	Refuelings  int `json:"refuelings"`
	Maintenance int `json:"maintenance"` // Werkstatttermine
	Images      int `json:"images"`
}

type File struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// openSQLite öffnet eine Datenbank ohne Migrationen (Sicherung, Prüfung, CLI).
func openSQLite(path, params string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)"+params)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// tables nennt die Tabellen einer Datenbank.
func tables(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// syncDir sichert Umbenennungen. Windows und manche Netzlaufwerke können Ordner
// nicht synchronisieren.
func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	err = f.Sync()
	if err != nil && runtime.GOOS != "windows" && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTSUP) {
		return err
	}
	return nil
}

// writeAtomic ersetzt path vollständig oder gar nicht.
func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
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
		return err
	}
	return syncDir(filepath.Dir(path))
}
