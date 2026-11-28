package selfupdate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

const signalFile = "selfupdate.request"

var ErrNotConfigured = errors.New("Selbst-Update ist auf diesem Server nicht eingerichtet (Host-Watcher fehlt, siehe README).")

// Updater stößt ein Update an: erst Datenbank-Backup, dann Signaldatei für
// den Host-Watcher. Der Container selbst baut und startet nichts.
type Updater struct {
	Checker   *Checker
	SignalDir string                  // leer = nicht eingerichtet
	Backup    func(name string) error // legt eine Datenbank-Sicherung unter diesem Dateinamen an
	Now       func() time.Time

	mu      sync.Mutex
	pending string
}

// Enabled: Signal-Ordner gesetzt und für den Container beschreibbar.
func (u *Updater) Enabled() bool {
	if u.SignalDir == "" {
		return false
	}
	f, err := os.CreateTemp(u.SignalDir, ".probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

func (u *Updater) Status() Status {
	s := u.Checker.Status()
	s.Enabled = u.Enabled()
	u.mu.Lock()
	s.Pending = u.pending
	u.mu.Unlock()
	return s
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// Apply akzeptiert nur das angebotene neuere Release, sichert die Datenbank
// und schreibt dann die Signaldatei (atomar per Umbenennen).
func (u *Updater) Apply(tag string) error {
	if !u.Enabled() {
		return ErrNotConfigured
	}
	s := u.Checker.Status()
	if !ValidTag(tag) || s.Latest == nil || s.Latest.Tag != tag || !s.Newer {
		return apperr.Invalid("Diese Version wird nicht als Update angeboten.")
	}
	name := fmt.Sprintf("pre-update-%s-%s-%s.db",
		unsafeChars.ReplaceAllString(s.Current, "_"), tag, u.Now().UTC().Format("20060102-150405"))
	if err := u.Backup(name); err != nil {
		return fmt.Errorf("Sicherung vor dem Update fehlgeschlagen: %w", err)
	}
	tmp := filepath.Join(u.SignalDir, signalFile+".tmp")
	if err := os.WriteFile(tmp, []byte(tag+"\n"), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(u.SignalDir, signalFile)); err != nil {
		return err
	}
	u.mu.Lock()
	u.pending = tag
	u.mu.Unlock()
	return nil
}
