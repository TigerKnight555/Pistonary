package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// ErrBusy: es läuft schon eine Sicherung oder Wiederherstellung.
var ErrBusy = apperr.Conflict("Es läuft bereits eine Sicherung oder Wiederherstellung.")

// errNotRecorded: der Ausgang eines Laufs ließ sich nicht speichern.
var errNotRecorded = errors.New("Stand der Sicherung nicht gespeichert")

// Service sichert und stellt wieder her. Nur ein Vorgang läuft gleichzeitig.
type Service struct {
	DataDir   string
	SecondDir string // optionales zweites Ziel, z. B. ein NAS
	Version   string
	Now       func() time.Time
	Location  *time.Location
	Restart   func() // beendet den Server, damit er neu gestartet wird

	ctx   context.Context // Lebensdauer des Servers
	store store

	op        sync.Mutex // hält während Sicherung, Prüfung und Wiederherstellung
	running   atomic.Bool
	restoring bool // unter op: Wiederherstellung steht an, nichts mehr starten
	staged    *staged
	wake      chan struct{}
	started   time.Time
}

// New: ctx endet beim Herunterfahren und bricht laufende Sicherungen ab.
func New(ctx context.Context, db *sql.DB, dataDir, secondDir, version string) *Service {
	s := &Service{
		DataDir: dataDir, SecondDir: secondDir, Version: version,
		Now: time.Now, Location: time.Local,
		ctx: ctx, store: store{db}, wake: make(chan struct{}, 1), started: time.Now(),
	}
	removeStale(s.Dir())
	if secondDir != "" {
		removeStale(secondDir)
	}
	return s
}

// Dir ist der Ordner der Sicherungen.
func (s *Service) Dir() string { return filepath.Join(s.DataDir, "backups") }

// Wait wartet, bis kein Vorgang mehr läuft.
func (s *Service) Wait() {
	s.op.Lock()
	defer s.op.Unlock()
}

func (s *Service) lock() (func(), error) {
	if !s.op.TryLock() {
		return nil, ErrBusy
	}
	if s.restoring {
		s.op.Unlock()
		return nil, apperr.Conflict("Eine Wiederherstellung steht an; Pistonary startet gleich neu.")
	}
	return s.op.Unlock, nil
}

func (s *Service) now() time.Time { return s.Now().In(s.Location) }

// Run legt jetzt eine Sicherung an und hält das Ergebnis fest. Ein Fehler des
// zweiten Ziels steht nur im Status.
func (s *Service) Run(ctx context.Context) error {
	_, err := s.backup(ctx)
	return err
}

func (s *Service) backup(ctx context.Context) (Result, error) {
	var none Result
	unlock, err := s.lock()
	if err != nil {
		return none, err
	}
	defer unlock()
	s.running.Store(true)
	defer s.running.Store(false)

	set, res, err := s.store.load(ctx)
	if err != nil {
		return none, err
	}
	now := s.now()
	attempt := now.UTC()
	res.LastAttempt = &attempt

	c, err := create(ctx, createOpts{dataDir: s.DataDir, dir: s.Dir(), prefix: prefixBackup, version: s.Version, now: now})
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return none, err // Herunterfahren ist kein Fehlschlag
		}
		log.Printf("Sicherung fehlgeschlagen: %v", err)
		res.Error = publicError(err)
		if day := now.Format(time.DateOnly); res.FailDay != day {
			res.FailDay, res.Failures = day, 0
		}
		res.Failures++
		if e := s.store.saveResult(ctx, res); e != nil {
			return res, errors.Join(errNotRecorded, e, err)
		}
		return res, err
	}
	res.LastSuccess, res.File, res.Size = &attempt, c.name, c.size
	res.Error, res.Warning, res.SecondError, res.FailDay, res.Failures = "", "", "", "", 0
	if n := len(c.manifest.MissingImages); n > 0 {
		res.Warning = fmt.Sprintf("%d Bild(er) fehlen auf der Festplatte und sind nicht in der Sicherung.", n)
	}
	pruneAll(s.Dir(), set.Keep)
	if s.SecondDir != "" {
		if err := copyTo(ctx, filepath.Join(s.Dir(), c.name), s.SecondDir, c.name); err != nil {
			log.Printf("Sicherung: zweites Ziel: %v", err)
			res.SecondError = publicError(err)
		} else {
			prune(s.SecondDir, backupName, set.Keep)
		}
	}
	log.Printf("Sicherung %s angelegt (%d Bytes)", c.name, c.size)
	if err := s.store.saveResult(ctx, res); err != nil {
		return res, errors.Join(errNotRecorded, err)
	}
	return res, nil
}

// copyTo kopiert vollständig oder gar nicht. Der Zielordner wird nicht angelegt:
// fehlt er, ist vermutlich das Netzlaufwerk nicht eingehängt.
func copyTo(ctx context.Context, from, dir, name string) error {
	if info, err := os.Stat(dir); err != nil {
		return err
	} else if !info.IsDir() {
		return errors.New("zweites Ziel ist kein Ordner")
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(dir, tmpPrefix+"*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name()) // nach dem Umbenennen ohne Wirkung
	defer out.Close()
	if _, err := io.Copy(out, ctxReader{ctx, in}); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(out.Name(), filepath.Join(dir, name))
}

// publicError übersetzt Fehler ohne Serverpfade für die Oberfläche.
func publicError(err error) string {
	var ve apperr.ValidationError
	switch {
	case errors.As(err, &ve):
		return ve.Msg
	case errors.Is(err, syscall.ENOSPC):
		return errNoSpace + "."
	case errors.Is(err, fs.ErrPermission):
		return "Keine Schreibrechte im Zielordner."
	case errors.Is(err, fs.ErrNotExist):
		return "Ordner oder Datei nicht gefunden (ist das Ziel eingehängt?)."
	}
	return "Unerwarteter Fehler, Details im Server-Protokoll."
}

// Entry ist eine vorhandene Sicherung.
type Entry struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"createdAt"`
	Safety    bool      `json:"safety"` // vor einer Wiederherstellung angelegt
}

// List liefert die Sicherungen, neueste zuerst.
func (s *Service) List() ([]Entry, error) {
	out := []Entry{}
	entries, err := os.ReadDir(s.Dir())
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || !downloadable(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		m := backupName.FindStringSubmatch(e.Name())
		safety := m == nil
		if safety {
			m = preRestoreName.FindStringSubmatch(e.Name())
		}
		at, err := time.ParseInLocation(stampLayout, m[1], s.Location)
		if err != nil {
			at = info.ModTime()
		}
		out = append(out, Entry{Name: e.Name(), Size: info.Size(), CreatedAt: at.UTC(), Safety: safety})
	}
	slices.SortFunc(out, func(a, b Entry) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

// path liefert den Pfad einer vorhandenen Sicherung; nur strenge Namen.
func (s *Service) path(name string) (string, error) {
	if !downloadable(name) {
		return "", apperr.ErrNotFound
	}
	path := filepath.Join(s.Dir(), name)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return "", apperr.ErrNotFound
	}
	return path, err
}

// Delete löscht eine Sicherung im Hauptziel.
func (s *Service) Delete(name string) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	path, err := s.path(name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// Status ist alles, was die Oberfläche anzeigt.
type Status struct {
	Settings
	Result
	NextRun      *time.Time     `json:"nextRun"`
	Running      bool           `json:"running"`
	SecondTarget bool           `json:"secondTarget"`
	Restore      *RestoreResult `json:"restore"`
	Files        []Entry        `json:"files"`
}

func (s *Service) Status(ctx context.Context) (Status, error) {
	set, res, err := s.store.load(ctx)
	if err != nil {
		return Status{}, err
	}
	files, err := s.List()
	if err != nil {
		return Status{}, err
	}
	st := Status{Settings: set, Result: res, Running: s.running.Load(), SecondTarget: s.SecondDir != "",
		Restore: readRestoreResult(s.DataDir), Files: files}
	if next := s.next(set, res); !next.IsZero() {
		if now := s.Now(); next.Before(now) {
			next = now
		}
		next = next.UTC()
		st.NextRun = &next
	}
	return st, nil
}

// SaveSettings speichert und weckt den Zeitplan.
func (s *Service) SaveSettings(ctx context.Context, set Settings) error {
	if err := s.store.saveSettings(ctx, set); err != nil {
		return err
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return nil
}
