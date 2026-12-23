package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// freeSpace ist für Tests ersetzbar.
var freeSpace = diskFree

const errNoSpace = "Nicht genug freier Speicherplatz"

type createOpts struct {
	dataDir string
	dir     string // Zielordner
	prefix  string // prefixBackup oder prefixPreRestore
	version string
	now     time.Time
}

type created struct {
	name     string
	size     int64
	manifest Manifest
	note     string // Einschränkung beim Wiederherstellen, für den Benutzer
	usable   bool   // hat die Prüfung der Wiederherstellung bestanden
}

// create schreibt eine Sicherung: unter vorläufigem Namen schreiben, fsync,
// prüfen, dann umbenennen. Der Speicherbedarf hängt nicht von der Größe ab.
func create(ctx context.Context, o createOpts) (created, error) {
	source := filepath.Join(o.dataDir, dbName)
	if _, err := os.Stat(source); err != nil {
		return created{}, fmt.Errorf("Datenbank: %w", err)
	}
	if err := os.MkdirAll(o.dir, 0o750); err != nil {
		return created{}, err
	}
	removeStale(o.dir, time.Hour) // vor der Platzprüfung
	if err := checkSpace(ctx, source, o.dir); err != nil {
		return created{}, err
	}
	work, err := os.MkdirTemp(o.dir, tmpPrefix+"*")
	if err != nil {
		return created{}, err
	}
	defer os.RemoveAll(work)

	tmp := filepath.Join(work, "backup.zip")
	m, err := snapshotToZip(ctx, o, source, work, tmp)
	// Wurde inzwischen ein Bild ersetzt, passt ein neuer Schnappschuss.
	if err == nil && len(m.MissingImages) > 0 && replaced(ctx, source, m.MissingImages) {
		if err = os.Remove(tmp); err == nil {
			m, err = snapshotToZip(ctx, o, source, work, tmp)
		}
	}
	if err != nil {
		return created{}, err
	}
	if err := verifyZip(ctx, tmp, m); err != nil {
		return created{}, fmt.Errorf("Prüfung der Sicherung: %w", err)
	}
	note, usable, err := rehearse(ctx, tmp, work)
	if err != nil {
		return created{}, err
	}
	info, err := os.Stat(tmp)
	if err != nil {
		return created{}, err
	}
	name, err := freeName(o.dir, o.prefix, o.now)
	if err != nil {
		return created{}, err
	}
	if err := os.Rename(tmp, filepath.Join(o.dir, name)); err != nil {
		return created{}, err
	}
	if err := syncDir(o.dir); err != nil {
		return created{name: name}, err // die Datei ist da und gehört uns
	}
	return created{name: name, size: info.Size(), manifest: m, note: note, usable: usable}, nil
}

// snapshotToZip schreibt einen Schnappschuss samt Bildern; die Kopie der
// Datenbank wird danach nicht mehr gebraucht.
func snapshotToZip(ctx context.Context, o createOpts, source, work, zipPath string) (Manifest, error) {
	snapshot := filepath.Join(work, dbName)
	m, images, err := takeSnapshot(ctx, source, snapshot)
	if err != nil {
		return m, err
	}
	step("snapshot")
	m.Format, m.AppVersion, m.CreatedAt = formatVersion, o.version, o.now.UTC().Truncate(time.Second)
	if err := writeZip(ctx, zipPath, snapshot, filepath.Join(o.dataDir, uploadsDir), images, &m); err != nil {
		return m, err
	}
	return m, os.Remove(snapshot)
}

// replaced: Auf mindestens eines der fehlenden Bilder verweist die laufende
// Datenbank nicht mehr.
func replaced(ctx context.Context, source string, missing []string) bool {
	db, err := openSQLite(source, "")
	if err != nil {
		return false
	}
	defer db.Close()
	for _, name := range missing {
		var known bool
		err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM attachments WHERE file_name = ?)`, name).Scan(&known)
		if err == nil && !known {
			return true
		}
	}
	return false
}

// rehearse spielt die Prüfung einer Wiederherstellung an der fertigen Sicherung
// durch. Ein Befund macht sie nicht wertlos, aber der Benutzer muss ihn kennen.
func rehearse(ctx context.Context, path, work string) (note string, usable bool, err error) {
	try := func(lim limits) error {
		dir, err := os.MkdirTemp(work, "check-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		_, err = unpack(ctx, path, dir, lim, false)
		return err
	}
	err = try(uiLimits)
	if errors.Is(err, errTooBig) {
		note = "Diese Sicherung ist zu groß für die Oberfläche und lässt sich nur auf der Kommandozeile wiederherstellen (siehe README)."
		err = try(noLimits)
	}
	var ve apperr.ValidationError
	switch {
	case err == nil:
		return note, true, nil
	case ctx.Err() != nil:
		return "", false, err
	case errors.Is(err, errNewer):
		note = "Die Datenbank stammt aus einer neueren Version von Pistonary. Diese Sicherung lässt sich nur mit der neueren Version wiederherstellen."
	case errors.As(err, &ve):
		note = "Diese Sicherung ließe sich nicht wiederherstellen: " + ve.Msg
	default:
		log.Printf("Sicherung prüfen: %v", err)
		note = "Es ließ sich nicht prüfen, ob diese Sicherung wiederherstellbar ist: " + publicError(err)
	}
	return note, false, nil
}

// freeName vergibt den Namen zur Ortszeit; gibt es ihn schon, eine Sekunde später.
func freeName(dir, prefix string, at time.Time) (string, error) {
	for range 3600 {
		name := prefix + at.Format(stampLayout) + ".zip"
		if _, err := os.Lstat(filepath.Join(dir, name)); errors.Is(err, fs.ErrNotExist) {
			return name, nil
		} else if err != nil {
			return "", err
		}
		at = at.Add(time.Second)
	}
	return "", errors.New("kein freier Dateiname für die Sicherung")
}

// checkSpace verlangt das Doppelte der Datenbank plus alle Bilder.
func checkSpace(ctx context.Context, source, dir string) error {
	free, ok := freeSpace(dir)
	if !ok {
		return nil
	}
	var need uint64
	for _, path := range []string{source, source + "-wal"} {
		if info, err := os.Stat(path); err == nil {
			need += 2 * uint64(info.Size())
		}
	}
	db, err := openSQLite(source, "")
	if err != nil {
		return err
	}
	defer db.Close()
	var images int64
	// Eine beschädigte Datenbank meldet der Schnappschuss selbst.
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(size_bytes), 0) FROM attachments`).Scan(&images); err == nil && images > 0 {
		need += uint64(images)
	}
	if free < need {
		return apperr.Invalid(fmt.Sprintf("%s für die Sicherung (nötig: %d MB, frei: %d MB).",
			errNoSpace, need>>20+1, free>>20))
	}
	return nil
}

// takeSnapshot kopiert die Datenbank konsistent (VACUUM INTO), entfernt die
// Sitzungen aus der Kopie und liest aus ihr Zähler und Bildnamen.
func takeSnapshot(ctx context.Context, source, target string) (Manifest, []string, error) {
	var m Manifest
	src, err := openSQLite(source, "")
	if err != nil {
		return m, nil, err
	}
	defer src.Close()
	if _, err := src.ExecContext(ctx, `VACUUM INTO ?`, target); err != nil {
		return m, nil, fmt.Errorf("Datenbank kopieren: %w", err)
	}
	// secure_delete überschreibt die gelöschten Sitzungen in der Datei.
	db, err := openSQLite(target, "&_pragma=journal_mode(DELETE)&_pragma=secure_delete(1)")
	if err != nil {
		return m, nil, err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `DELETE FROM sessions`); err != nil {
		return m, nil, err
	}
	names, err := tables(ctx, db)
	if err != nil {
		return m, nil, err
	}
	if slices.Contains(names, "app_settings") {
		// Der Stand der Läufe („gerade begonnen“) hat in der Sicherung nichts verloren.
		if _, err := db.ExecContext(ctx, `DELETE FROM app_settings WHERE key = ?`, keyResult); err != nil {
			return m, nil, err
		}
	}
	if err := integrityCheck(ctx, db); err != nil {
		return m, nil, err
	}
	if m.Schema, m.Counts, err = describe(ctx, db, names); err != nil {
		return m, nil, err
	}
	if !slices.Contains(names, "attachments") {
		return m, nil, db.Close()
	}
	rows, err := db.QueryContext(ctx, `SELECT file_name FROM attachments ORDER BY file_name`)
	if err != nil {
		return m, nil, err
	}
	defer rows.Close()
	var images []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return m, nil, err
		}
		images = append(images, name)
	}
	if err := rows.Err(); err != nil {
		return m, nil, err
	}
	return m, images, db.Close()
}

func integrityCheck(ctx context.Context, db *sql.DB) error {
	var result string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&result); err != nil {
		return fmt.Errorf("integrity_check: %w", err)
	}
	if result != "ok" {
		return apperr.Invalid("Die Datenbank ist beschädigt (integrity_check).")
	}
	return nil
}

// describe liest Schema-Stand und Zähler; ältere Datenbanken haben noch nicht
// alle Tabellen. Images bleibt 0 (zählt die Zip-Datei).
func describe(ctx context.Context, db *sql.DB, names []string) (schema int, c Counts, err error) {
	if err = db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&schema); err != nil {
		return schema, c, err
	}
	for table, n := range map[string]*int{"users": &c.Users, "cars": &c.Cars, "refuelings": &c.Refuelings, "visits": &c.Maintenance} {
		if !slices.Contains(names, table) {
			continue
		}
		if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(n); err != nil {
			return schema, c, err
		}
	}
	return schema, c, nil
}

// ctxReader bricht lange Kopien beim Herunterfahren ab.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func writeZip(ctx context.Context, path, snapshot, uploads string, images []string, m *Manifest) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	z := zip.NewWriter(f)

	add := func(name, from string, method uint16) error {
		in, err := os.Open(from)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: m.CreatedAt})
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(out, h), ctxReader{ctx, in})
		if err != nil {
			return err
		}
		m.Files = append(m.Files, File{Name: name, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))})
		return nil
	}

	if err := add(dbName, snapshot, zip.Deflate); err != nil {
		return err
	}
	for _, name := range images {
		if !imageName.MatchString(name) {
			log.Printf("Sicherung: ungültiger Bildname %q übersprungen", name)
			m.MissingImages = append(m.MissingImages, name)
			continue
		}
		// JPEG ist schon komprimiert: unverändert speichern.
		err := add(uploadsPrefix+name, filepath.Join(uploads, name), zip.Store)
		if errors.Is(err, fs.ErrNotExist) {
			log.Printf("Sicherung: Bild %s fehlt auf der Festplatte", name)
			m.MissingImages = append(m.MissingImages, name)
			continue
		}
		if err != nil {
			return err
		}
		m.Counts.Images++
	}
	out, err := z.CreateHeader(&zip.FileHeader{Name: manifestName, Method: zip.Deflate, Modified: m.CreatedAt})
	if err != nil {
		return err
	}
	if err := json.NewEncoder(out).Encode(m); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

// verifyZip öffnet die fertige Datei erneut und vergleicht alle Prüfsummen. Die
// Datenbank selbst wurde als Schnappschuss mit integrity_check geprüft; dieselbe
// Prüfsumme heißt dieselbe Datei.
func verifyZip(ctx context.Context, path string, m Manifest) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	entries := map[string]*zip.File{}
	for _, e := range z.File {
		entries[e.Name] = e
	}
	if entries[manifestName] == nil || len(entries) != len(m.Files)+1 {
		return errors.New("Inhalt unvollständig")
	}
	for _, want := range m.Files {
		e := entries[want.Name]
		if e == nil {
			return fmt.Errorf("%s fehlt", want.Name)
		}
		if err := copyChecked(ctx, io.Discard, e, want); err != nil {
			return err
		}
	}
	return nil
}

// copyChecked entpackt einen Eintrag nach w und prüft Größe und Prüfsumme.
func copyChecked(ctx context.Context, w io.Writer, e *zip.File, want File) error {
	r, err := e.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(ctxReader{ctx, r}, want.Size+1))
	if err != nil {
		return err
	}
	if n != want.Size || hex.EncodeToString(h.Sum(nil)) != want.SHA256 {
		return fmt.Errorf("Prüfsumme von %s stimmt nicht", want.Name)
	}
	return nil
}
