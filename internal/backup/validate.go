package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/storage"
)

const (
	// MaxUpload ist die größte Sicherung, die hochgeladen werden kann.
	MaxUpload = 2 << 30
)

// limits schützen den Server vor übergroßen Dateien aus dem Browser. Auf der
// Kommandozeile gelten sie nicht: Eine echte Sicherung darf nie daran scheitern.
type limits struct {
	unpacked  uint64
	directory uint64 // Inhaltsverzeichnis
	manifest  uint64
}

var (
	uiLimits = limits{unpacked: 4 << 30, directory: 8 << 20, manifest: 4 << 20}
	noLimits = limits{unpacked: math.MaxUint64, directory: math.MaxInt64, manifest: 1 << 30}
)

// Preview beschreibt eine geprüfte Sicherung.
type Preview struct {
	CreatedAt  time.Time `json:"createdAt"`
	AppVersion string    `json:"appVersion"`
	Counts     Counts    `json:"counts"`
	Missing    int       `json:"missingImages"`
}

func invalid(msg string) error { return apperr.Invalid(msg) }

var (
	errNotBackup = apperr.Invalid("Die Datei ist keine gültige Pistonary-Sicherung.")
	errTooBig    = apperr.Invalid("Die Sicherung ist entpackt zu groß. Bitte auf der Kommandozeile wiederherstellen (siehe README).")
	errNewer     = apperr.Invalid("Die Sicherung stammt aus einer neueren Version. Bitte zuerst Pistonary aktualisieren.")
)

// checkDirectory begrenzt das Inhaltsverzeichnis, bevor archive/zip es
// vollständig in den Speicher liest.
func checkDirectory(f *os.File, size int64, lim limits) error {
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
	if end < 0 || dirSize > uint64(end) || records > dirSize/46 || dirOffset != uint64(end)-dirSize {
		return errNotBackup
	}
	if dirSize > lim.directory {
		return errTooBig
	}
	return nil
}

// unpack prüft die Zip-Datei vollständig und entpackt sie nach dir. Am laufenden
// Stand ändert sich dabei nichts. Ohne images bleiben die Bilder ungelesen (für
// frisch angelegte Sicherungen, deren Prüfsummen schon verglichen sind).
func unpack(ctx context.Context, path, dir string, lim limits, images bool) (Preview, error) {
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
	if err := checkDirectory(f, info.Size(), lim); err != nil {
		return p, err
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return p, errNotBackup
	}

	entries := map[string]*zip.File{}
	var total, need uint64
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
		if e.UncompressedSize64 > lim.unpacked-total {
			return p, errTooBig
		}
		total += e.UncompressedSize64
		if images || !isImage {
			need += e.UncompressedSize64
		}
		entries[name] = e
	}
	if entries[manifestName] == nil || entries[dbName] == nil {
		return p, errNotBackup
	}
	if free, ok := freeSpace(dir); ok && free < need {
		return p, invalid(errNoSpace + " zum Entpacken der Sicherung.")
	}

	m, err := readManifest(entries[manifestName], lim)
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
	count := 0
	for _, want := range m.Files {
		e := entries[want.Name]
		if e == nil || want.Name == manifestName || seen[want.Name] ||
			want.Size < 0 || uint64(want.Size) != e.UncompressedSize64 {
			return p, invalid("Inhalt und Manifest der Sicherung passen nicht zusammen.")
		}
		seen[want.Name] = true
		if want.Name != dbName {
			count++
			if !images {
				continue
			}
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
	counts.Images = count
	return Preview{CreatedAt: m.CreatedAt, AppVersion: m.AppVersion, Counts: counts, Missing: len(m.MissingImages)}, nil
}

func readManifest(e *zip.File, lim limits) (Manifest, error) {
	var m Manifest
	if e.UncompressedSize64 > lim.manifest {
		return m, errTooBig
	}
	r, err := e.Open()
	if err != nil {
		return m, errNotBackup
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, int64(lim.manifest)))
	// Echte Einträge sind lang. Winzige würden im Speicher ein Vielfaches belegen.
	if err != nil || bytes.Count(b, []byte{','}) > len(b)/16+100 {
		return m, errNotBackup
	}
	if err := json.Unmarshal(b, &m); err != nil {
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
