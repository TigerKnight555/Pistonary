package backup

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// ConfirmWord muss zur Bestätigung getippt werden.
const ConfirmWord = "WIEDERHERSTELLEN"

const stagedTTL = time.Hour

// staged ist die eine geprüfte, noch nicht bestätigte Sicherung.
type staged struct {
	token  string
	dir    string
	at     time.Time
	onlyDB bool // ohne Bilder; die jetzigen bleiben
}

// Staged ist die Antwort auf die Prüfung.
type Staged struct {
	Token   string  `json:"token"`
	Preview Preview `json:"preview"`
}

var errUploading = apperr.Conflict("Es wird bereits eine Sicherung hochgeladen.")

// beginUpload erlaubt einen Upload zur Zeit und nur, wenn er Platz hat (size
// unbekannt: -1).
func (s *Service) beginUpload(size int64) (end func(), err error) {
	if !s.uploading.CompareAndSwap(false, true) {
		return nil, errUploading
	}
	end = func() { s.uploading.Store(false) }
	if free, ok := freeSpace(s.DataDir); ok && size > 0 && free < uint64(size) {
		end()
		return nil, apperr.Invalid(errNoSpace + " zum Hochladen der Sicherung.")
	}
	return end, nil
}

// SaveUpload schreibt einen Upload in den Wiederherstellungsordner. Der Aufrufer
// löscht die Datei nach der Prüfung.
func (s *Service) SaveUpload(ctx context.Context, r io.Reader) (string, error) {
	if err := os.MkdirAll(restoreDir(s.DataDir), 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(restoreDir(s.DataDir), "upload-*.zip")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, ctxReader{ctx, r})
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// Check prüft eine vorhandene Sicherung.
func (s *Service) Check(ctx context.Context, name string) (Staged, error) {
	path, err := s.path(name)
	if err != nil {
		return Staged{}, err
	}
	return s.CheckFile(ctx, path)
}

// CheckFile prüft die Zip-Datei und legt den entpackten Stand bereit. Eine
// frühere Vorschau verfällt.
func (s *Service) CheckFile(ctx context.Context, path string) (Staged, error) {
	return s.stage(false, func(dir string) (Preview, error) { return unpack(ctx, path, dir, uiLimits, true) })
}

// stage lässt fill einen geprüften Stand in einen neuen Ordner legen.
func (s *Service) stage(onlyDB bool, fill func(dir string) (Preview, error)) (Staged, error) {
	unlock, err := s.lock()
	if err != nil {
		return Staged{}, err
	}
	defer unlock()
	s.discard()
	if err := os.MkdirAll(restoreDir(s.DataDir), 0o700); err != nil {
		return Staged{}, err
	}
	dir, err := os.MkdirTemp(restoreDir(s.DataDir), "staged-*")
	if err != nil {
		return Staged{}, err
	}
	preview, err := fill(dir)
	if err != nil {
		os.RemoveAll(dir)
		return Staged{}, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		os.RemoveAll(dir)
		return Staged{}, err
	}
	s.staged = &staged{token: hex.EncodeToString(random[:]), dir: dir, at: s.Now(), onlyDB: onlyDB}
	return Staged{Token: s.staged.token, Preview: preview}, nil
}

// discard braucht op.
func (s *Service) discard() {
	if s.staged != nil {
		if err := os.RemoveAll(s.staged.dir); err != nil {
			log.Printf("Vorschau verwerfen: %v", err)
		}
		s.staged = nil
	}
}

// expiredPreview braucht op. Eine verstellte Uhr lässt die Vorschau eher verfallen.
func (s *Service) expiredPreview() bool {
	return s.staged != nil && s.Now().Sub(s.staged.at).Abs() >= stagedTTL
}

// matches braucht op.
func (s *Service) matches(token string) bool {
	return s.staged != nil && subtle.ConstantTimeCompare([]byte(token), []byte(s.staged.token)) == 1
}

// dropExpired löscht eine abgelaufene Vorschau; der Zeitplan ruft es regelmäßig.
func (s *Service) dropExpired() {
	if unlock, err := s.lock(); err == nil {
		defer unlock()
		if s.expiredPreview() {
			s.discard()
		}
	}
}

// Cancel verwirft die Vorschau.
func (s *Service) Cancel(token string) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if s.matches(token) || s.expiredPreview() {
		s.discard()
	}
	return nil
}

// Confirm sichert den jetzigen Stand, merkt die Wiederherstellung vor und
// beendet den Server. Eingespielt wird beim nächsten Start.
func (s *Service) Confirm(ctx context.Context, token, word string) error {
	if word != ConfirmWord {
		return apperr.Invalid("Zur Bestätigung bitte " + ConfirmWord + " eingeben.")
	}
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if !s.matches(token) || s.expiredPreview() {
		return apperr.Invalid("Die Vorschau ist abgelaufen. Bitte die Sicherung erneut prüfen.")
	}
	thaw := s.freeze()
	defer func() {
		if !s.restoring {
			thaw()
		}
	}()
	m, err := s.secure(ctx)
	if err != nil {
		log.Printf("Sicherung vor der Wiederherstellung: %v", err)
		return apperr.Invalid("Der jetzige Stand konnte nicht gesichert werden, es wurde nichts geändert: " + publicError(err))
	}
	if err := s.schedule(m); err != nil {
		log.Printf("Wiederherstellung vormerken: %v", err)
		return apperr.Invalid("Die Wiederherstellung konnte nicht vorgemerkt werden, es wurde nichts geändert: " + publicError(err))
	}
	log.Printf("Wiederherstellung vorgemerkt, vorheriger Stand in %s; Neustart", m.Safety)
	s.restoring, s.staged = true, nil
	if s.Restart != nil {
		s.Restart()
	}
	return nil
}

// secure sichert den jetzigen Stand und liefert den Marker, der genau diesen
// Stand ersetzen darf.
func (s *Service) secure(ctx context.Context) (marker, error) {
	var m marker
	live := filepath.Join(s.DataDir, dbName)
	before, err := fingerprint(ctx, live)
	if err != nil {
		return m, err
	}
	c, err := create(ctx, createOpts{dataDir: s.DataDir, dir: s.Dir(), prefix: prefixPreRestore, version: s.Version, now: s.now()})
	if err != nil {
		return m, err
	}
	if c.note != "" {
		log.Printf("Sicherheitskopie %s: %s", c.name, c.note)
	}
	values, err := s.store.own(ctx)
	if err != nil && !strings.Contains(err.Error(), noSettings) {
		return m, err
	}
	// Ohne nachweislich vorhandene Kopie des alten Stands wird nichts ersetzt.
	if err := verifyZip(ctx, filepath.Join(s.Dir(), c.name), c.manifest); err != nil {
		return m, fmt.Errorf("Sicherheitskopie %s: %w", c.name, err)
	}
	return marker{Fingerprint: before, Settings: values, Safety: c.name, Note: c.note}, nil
}

// schedule merkt den geprüften Stand vor (braucht op). Scheitert das, bleibt
// kein Marker zurück.
func (s *Service) schedule(m marker) error {
	m.Staged, m.KeepUploads, m.CreatedAt = filepath.Base(s.staged.dir), s.staged.onlyDB, clock().UTC()
	// Der frühere Ausgang darf nicht als der neue erscheinen.
	if err := os.Remove(resultPath(s.DataDir)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	err := writeMarker(s.DataDir, m)
	if err != nil {
		if e := dropMarker(s.DataDir); e != nil {
			log.Printf("Vormerkung zurücknehmen: %v", e)
		}
	}
	return err
}
