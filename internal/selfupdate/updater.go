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

// ErrBackupFailed: die Datenbank-Sicherung vor dem Update ist fehlgeschlagen;
// das Update wurde nicht angefordert.
var ErrBackupFailed = errors.New("Sicherung vor dem Update fehlgeschlagen")

// Updater stößt ein Update an: erst Datenbank-Backup, dann Signaldatei für
// den Host-Watcher. Der Container selbst baut und startet nichts.
type Updater struct {
	Checker   *Checker
	SignalDir string                  // leer = nicht eingerichtet
	Backup    func(name string) error // legt eine Datenbank-Sicherung unter diesem Dateinamen an
	Now       func() time.Time

	applyMu   sync.Mutex // serialisiert Apply über die gesamte Dauer
	mu        sync.Mutex // schützt pending
	pending   string
	pendingAt time.Time
}

// pendingTTL: so lange gilt eine Anforderung als laufend (Zeitlimit des Watchers).
// Scheitert das Update, läuft der Container weiter; danach darf es erneut versucht werden.
const pendingTTL = 45 * time.Minute

// currentPending liefert die laufende Anforderung oder "" (nach Ablauf der Frist).
func (u *Updater) currentPending() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.pending != "" && u.Now().Sub(u.pendingAt) > pendingTTL {
		u.pending = ""
	}
	return u.pending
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
	s.Pending = u.currentPending()
	return s
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// Apply akzeptiert nur das angebotene neuere Release, sichert die Datenbank
// und schreibt dann die Signaldatei (atomar per Umbenennen).
func (u *Updater) Apply(tag string) error {
	u.applyMu.Lock()
	defer u.applyMu.Unlock()
	if !u.Enabled() {
		return ErrNotConfigured
	}
	if pending := u.currentPending(); pending != "" {
		return apperr.Invalid(fmt.Sprintf("Update auf %s ist bereits angefordert.", pending))
	}
	s := u.Checker.Status()
	if !ValidTag(tag) || s.Latest == nil || s.Latest.Tag != tag || !s.Newer {
		return apperr.Invalid("Diese Version wird nicht als Update angeboten.")
	}
	name := fmt.Sprintf("pre-update-%s-%s-%s.db",
		unsafeChars.ReplaceAllString(s.Current, "_"), tag, u.Now().UTC().Format("20060102-150405"))
	if err := u.Backup(name); err != nil {
		return fmt.Errorf("%w: %v", ErrBackupFailed, err)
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
	u.pendingAt = u.Now()
	u.mu.Unlock()
	return nil
}
