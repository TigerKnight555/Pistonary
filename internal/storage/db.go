// Package storage öffnet die SQLite-Datenbank und wendet Migrationen an.
package storage

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// DB ist die geöffnete Datenbank. Stores bekommen db.DB (*sql.DB).
type DB struct{ *sql.DB }

func Open(path string) (*DB, error) {
	sqldb, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	// Eine Verbindung reicht für einen Homeserver und verhindert SQLITE_BUSY
	// bei parallelen Schreibzugriffen.
	sqldb.SetMaxOpenConns(1)
	db := &DB{sqldb}
	if err := db.migrate(); err != nil {
		sqldb.Close()
		return nil, err
	}
	return db, nil
}

// migrate wendet alle noch nicht eingespielten migrations/NNNN_name.sql in
// Nummernreihenfolge an, jede in einer eigenen Transaktion.
//
// Regeln:
//   - Versionsnummern müssen eindeutig sein; zwei Dateien mit derselben Nummer
//     (z. B. aus verschiedenen Branches) lassen den Start mit einem Fehler scheitern.
//   - Beginnt eine Datei mit der exakten ersten Zeile
//     "-- pistonary:foreign-keys-off" (nötig für Tabellen-Rebuilds, sonst würde
//     DROP TABLE per ON DELETE CASCADE Kindzeilen löschen), läuft
//     PRAGMA foreign_keys=OFF vor BEGIN, PRAGMA foreign_key_check vor dem Commit
//     (jede Zeile = Rollback + Fehler) und danach immer PRAGMA foreign_keys=ON.
//     Das funktioniert, weil der Pool genau eine Verbindung hat.
func (db *DB) migrate() error { return db.migrateFS(migrations, "migrations") }

const fkOffMarker = "-- pistonary:foreign-keys-off"

func (db *DB) migrateFS(fsys fs.FS, dir string) error { return db.migrateTo(fsys, dir, math.MaxInt) }

// migrateTo hört bei der Version last auf (für den Schema-Vergleich in schema.go).
func (db *DB) migrateTo(fsys fs.FS, dir string, last int) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	seen := map[int]string{}
	versions := make([]int, len(entries))
	for i, e := range entries {
		name := e.Name()
		version, err := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if err != nil {
			return fmt.Errorf("migration %s: Dateiname muss mit einer Nummer beginnen", name)
		}
		if other, dup := seen[version]; dup {
			return fmt.Errorf("migration %s: Versionsnummer %d doppelt vergeben (auch %s)", name, version, other)
		}
		seen[version] = name
		versions[i] = version
	}
	for i, e := range entries {
		name, version := e.Name(), versions[i]
		if version > last {
			continue
		}
		var done int
		if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version).Scan(&done); err != nil {
			return err
		}
		if done > 0 {
			continue
		}
		body, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return err
		}
		if err := db.apply(name, version, string(body)); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) apply(name string, version int, body string) (err error) {
	first, _, _ := strings.Cut(body, "\n")
	fkOff := strings.TrimRight(first, "\r") == fkOffMarker
	if fkOff {
		if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
			return err
		}
		defer func() {
			if _, e := db.Exec(`PRAGMA foreign_keys=ON`); e != nil && err == nil {
				err = e
			}
		}()
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(body); err != nil {
		tx.Rollback()
		return fmt.Errorf("migration %s: %w", name, err)
	}
	if fkOff {
		rows, err := tx.Query(`PRAGMA foreign_key_check`)
		if err != nil {
			tx.Rollback()
			return err
		}
		violation := rows.Next()
		rows.Close()
		if violation {
			tx.Rollback()
			return fmt.Errorf("migration %s: foreign_key_check meldet Verstöße", name)
		}
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)`,
		version, time.Now().UTC().Format(time.RFC3339)); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// BackupTo schreibt eine konsistente Kopie der Datenbank nach path (VACUUM INTO).
// Fehlende Ordner werden angelegt; existiert path schon, schlägt es fehl.
func (db *DB) BackupTo(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("Backup-Datei %s existiert bereits", path)
	}
	_, err := db.Exec(`VACUUM INTO ?`, path)
	return err
}

// LatestVersion ist die höchste Migrationsnummer, die dieses Programm kennt.
func LatestVersion() int {
	entries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return 0
	}
	latest := 0
	for _, e := range entries {
		if v, err := strconv.Atoi(strings.SplitN(e.Name(), "_", 2)[0]); err == nil && v > latest {
			latest = v
		}
	}
	return latest
}
