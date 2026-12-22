package backup

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// ConfirmWord muss zur Bestätigung getippt werden.
const ConfirmWord = "WIEDERHERSTELLEN"

const stagedTTL = time.Hour

// staged ist die eine geprüfte, noch nicht bestätigte Sicherung.
type staged struct {
	token string
	dir   string
	at    time.Time
}

// Staged ist die Antwort auf die Prüfung.
type Staged struct {
	Token   string  `json:"token"`
	Preview Preview `json:"preview"`
}

// SaveUpload schreibt einen Upload in den Wiederherstellungsordner. Der Aufrufer
// löscht die Datei nach der Prüfung.
func (s *Service) SaveUpload(r io.Reader) (string, error) {
	if err := os.MkdirAll(restoreDir(s.DataDir), 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(restoreDir(s.DataDir), "upload-*.zip")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, r)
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
	preview, err := unpack(ctx, path, dir)
	if err != nil {
		os.RemoveAll(dir)
		return Staged{}, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		os.RemoveAll(dir)
		return Staged{}, err
	}
	s.staged = &staged{token: hex.EncodeToString(random[:]), dir: dir, at: s.Now()}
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

// matches braucht op.
func (s *Service) matches(token string) bool {
	return s.staged != nil && s.Now().Sub(s.staged.at) < stagedTTL &&
		subtle.ConstantTimeCompare([]byte(token), []byte(s.staged.token)) == 1
}

// Cancel verwirft die Vorschau.
func (s *Service) Cancel(token string) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if s.matches(token) {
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
	if !s.matches(token) {
		return apperr.Invalid("Die Vorschau ist abgelaufen. Bitte die Sicherung erneut prüfen.")
	}
	c, err := create(ctx, createOpts{dataDir: s.DataDir, dir: s.Dir(), prefix: prefixPreRestore, version: s.Version, now: s.now()})
	if err != nil {
		log.Printf("Sicherung vor der Wiederherstellung: %v", err)
		return apperr.Invalid("Der jetzige Stand konnte nicht gesichert werden, es wurde nichts geändert: " + publicError(err))
	}
	prune(s.Dir(), preRestoreName, keepSafety)
	if err := writeMarker(s.DataDir, marker{Staged: filepath.Base(s.staged.dir)}); err != nil {
		return err
	}
	log.Printf("Wiederherstellung vorgemerkt, vorheriger Stand in %s; Neustart", c.name)
	s.restoring, s.staged = true, nil
	if s.Restart != nil {
		s.Restart()
	}
	return nil
}
