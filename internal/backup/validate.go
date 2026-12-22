package backup

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/storage"
)

const (
	// MaxUpload ist die größte Sicherung, die hochgeladen werden kann.
	MaxUpload = 2 << 30

	maxUnpacked  = 4 << 30
	maxDirectory = 8 << 20 // Inhaltsverzeichnis: genug für Zehntausende Bilder
	maxManifest  = 16 << 20
)

var requiredTables = []string{"schema_migrations", "users", "sessions", "cars", "attachments", "refuelings",
	"maintenance_types", "car_maintenance_settings", "visits", "visit_items", "visit_parts", "todos",
	"events", "expenses", "app_settings"}

// Preview beschreibt eine geprüfte Sicherung.
type Preview struct {
	CreatedAt  time.Time `json:"createdAt"`
	AppVersion string    `json:"appVersion"`
	Counts     Counts    `json:"counts"`
	Missing    int       `json:"missingImages"`
}

func invalid(msg string) error { return apperr.Invalid(msg) }

var errNotBackup = apperr.Invalid("Die Datei ist keine gültige Pistonary-Sicherung.")

// checkDirectory begrenzt das Inhaltsverzeichnis, bevor archive/zip es
// vollständig in den Speicher liest.
func checkDirectory(f *os.File, size int64) error {
	tail := make([]byte, min(size, 22+65535))
	if _, err := f.ReadAt(tail, size-int64(len(tail))); err != nil {
		return err
	}
	le := binary.LittleEndian
	i := len(tail) - 22
	for ; i >= 0 && le.Uint32(tail[i:]) != 0x06054b50; i-- {
	}
	if i < 0 || i+22+int(le.Uint16(tail[i+20:])) > len(tail) {
		return errNotBackup
	}
	end := size - int64(len(tail)) + int64(i)
	records := uint64(le.Uint16(tail[i+10:]))
	dirSize, dirOffset := uint64(le.Uint32(tail[i+12:])), uint64(le.Uint32(tail[i+16:]))
	if records == 0xffff || dirSize == 0xffff || dirOffset == 0xffffffff {
		var loc [20]byte
		if _, err := f.ReadAt(loc[:], end-20); err == nil && le.Uint32(loc[:]) == 0x07064b50 {
			pos := int64(le.Uint64(loc[8:]))
			var rec [56]byte
			if _, err := f.ReadAt(rec[:], pos); err != nil || le.Uint32(rec[:]) != 0x06064b50 {
				return errNotBackup
			}
			records, dirSize, dirOffset, end = le.Uint64(rec[32:]), le.Uint64(rec[40:]), le.Uint64(rec[48:]), pos
		}
	}
	if dirSize > maxDirectory || records > dirSize/46 || end < 0 || dirOffset+dirSize != uint64(end) {
		return errNotBackup
	}
	return nil
}

// unpack prüft die Zip-Datei vollständig und entpackt sie nach dir. Am laufenden
// Stand ändert sich dabei nichts.
func unpack(ctx context.Context, path, dir string) (Preview, error) {
	var p Preview
	f, err := os.Open(path)
	if err != nil {
		return p, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return p, err
	}
	if info.Size() < 22 {
		return p, errNotBackup
	}
	if err := checkDirectory(f, info.Size()); err != nil {
		return p, err
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return p, errNotBackup
	}

	entries := map[string]*zip.File{}
	var total uint64
	for _, e := range z.File {
		name := e.Name
		image, isImage := strings.CutPrefix(name, uploadsPrefix)
		if name != manifestName && name != dbName && !(isImage && imageName.MatchString(image)) {
			return p, invalid("Die Sicherung enthält unerlaubte Dateinamen.")
		}
		if entries[name] != nil {
			return p, invalid("Die Sicherung enthält doppelte Einträge.")
		}
		if e.Mode()&fs.ModeType != 0 || (e.Method != zip.Store && e.Method != zip.Deflate) {
			return p, invalid("Die Sicherung enthält unerlaubte Einträge.")
		}
		if e.UncompressedSize64 > maxUnpacked || total+e.UncompressedSize64 > maxUnpacked {
			return p, invalid("Die Sicherung ist entpackt zu groß.")
		}
		total += e.UncompressedSize64
		entries[name] = e
	}
	if entries[manifestName] == nil || entries[dbName] == nil {
		return p, errNotBackup
	}
	if free, ok := freeSpace(dir); ok && free < total {
		return p, invalid(errNoSpace + " zum Entpacken der Sicherung.")
	}

	m, err := readManifest(entries[manifestName])
	if err != nil {
		return p, err
	}
	if m.Format != formatVersion {
		return p, invalid("Unbekanntes Sicherungsformat.")
	}
	if m.Schema > storage.LatestVersion() {
		return p, errNewer
	}
	if len(m.Files) != len(entries)-1 {
		return p, invalid("Inhalt und Manifest der Sicherung passen nicht zusammen.")
	}
	if err := os.MkdirAll(filepath.Join(dir, "uploads"), 0o700); err != nil {
		return p, err
	}
	seen := map[string]bool{}
	images := 0
	for _, want := range m.Files {
		e := entries[want.Name]
		if e == nil || want.Name == manifestName || seen[want.Name] ||
			want.Size < 0 || uint64(want.Size) != e.UncompressedSize64 {
			return p, invalid("Inhalt und Manifest der Sicherung passen nicht zusammen.")
		}
		seen[want.Name] = true
		if want.Name != dbName {
			images++
		}
		if err := extract(ctx, filepath.Join(dir, filepath.FromSlash(want.Name)), e, want); err != nil {
			return p, err
		}
	}
	for _, d := range []string{filepath.Join(dir, "uploads"), dir} {
		if err := syncDir(d); err != nil {
			return p, err
		}
	}
	counts, err := checkDatabase(ctx, filepath.Join(dir, dbName))
	if err != nil {
		return p, err
	}
	counts.Images = images
	return Preview{CreatedAt: m.CreatedAt, AppVersion: m.AppVersion, Counts: counts, Missing: len(m.MissingImages)}, nil
}

var errNewer = apperr.Invalid("Backup stammt aus einer neueren Version. Bitte zuerst Pistonary aktualisieren.")

func readManifest(e *zip.File) (Manifest, error) {
	var m Manifest
	if e.UncompressedSize64 > maxManifest {
		return m, errNotBackup
	}
	r, err := e.Open()
	if err != nil {
		return m, errNotBackup
	}
	defer r.Close()
	if err := json.NewDecoder(io.LimitReader(r, maxManifest)).Decode(&m); err != nil {
		return m, errNotBackup
	}
	return m, nil
}

func extract(ctx context.Context, path string, e *zip.File, want File) error {
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	if err := copyChecked(ctx, out, e, want); err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) || ctx.Err() != nil {
			return err // Fehler beim Schreiben, nicht der Sicherung
		}
		log.Printf("Sicherung prüfen: %v", err)
		return invalid("Die Sicherung ist beschädigt (Prüfsumme stimmt nicht).")
	}
	if err := out.Sync(); err != nil {
		return err
	}
	return out.Close()
}

// checkDatabase prüft die entpackte Datenbank und entfernt Sitzungen.
func checkDatabase(ctx context.Context, path string) (Counts, error) {
	var c Counts
	header := make([]byte, 16)
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	_, err = io.ReadFull(f, header)
	f.Close()
	if err != nil || string(header) != "SQLite format 3\x00" {
		return c, invalid("Die Sicherung enthält keine SQLite-Datenbank.")
	}
	db, err := openSQLite(path, "&_pragma=journal_mode(DELETE)&_pragma=secure_delete(1)&_pragma=trusted_schema(0)")
	if err != nil {
		return c, err
	}
	defer db.Close()

	broken := invalid("Die Datenbank in der Sicherung ist beschädigt.")
	if err := integrityCheck(ctx, db); err != nil {
		log.Printf("Sicherung prüfen: %v", err)
		return c, broken
	}
	rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return c, broken
	}
	violated := rows.Next()
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || violated {
		return c, broken
	}

	rows, err = db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return c, broken
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return c, broken
		}
		tables = append(tables, name)
	}
	rows.Close()
	for _, t := range requiredTables {
		if !slices.Contains(tables, t) {
			return c, invalid(fmt.Sprintf("In der Datenbank der Sicherung fehlt die Tabelle %q.", t))
		}
	}
	schema, c, err := describe(ctx, db)
	if err != nil {
		return c, broken
	}
	if schema > storage.LatestVersion() {
		return c, errNewer
	}
	var admins int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE is_admin = 1`).Scan(&admins); err != nil {
		return c, broken
	}
	if admins == 0 {
		return c, invalid("Die Sicherung enthält keinen Administrator.")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM sessions`); err != nil {
		return c, broken
	}
	return c, db.Close()
}
