package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	copying   atomic.Bool  // Kopie ins zweite Ziel; hängt sie, bleibt es dabei
	uploading atomic.Bool  // höchstens ein Upload
	frozen    atomic.Bool  // schreibende Anfragen abweisen (siehe Guard)
	writes    sync.RWMutex // gelesen von jeder schreibenden Anfrage
	restoring bool         // unter op: Wiederherstellung steht an, nichts mehr starten
	staged    *staged
	wake      chan struct{}
	started   time.Time
}

// New: ctx endet beim Herunterfahren und bricht laufende Sicherungen ab.
func New(ctx context.Context, db *sql.DB, dataDir, secondDir, version string) *Service {
	return &Service{
		DataDir: dataDir, SecondDir: secondDir, Version: version,
		Now: time.Now, Location: time.Local,
		ctx: ctx, store: store{db}, wake: make(chan struct{}, 1), started: time.Now(),
	}
}

// Dir ist der Ordner der Sicherungen.
func (s *Service) Dir() string { return filepath.Join(s.DataDir, "backups") }

// Wait wartet, bis kein Vorgang mehr läuft. Eine Kopie ins zweite Ziel zählt
// nicht; sie berührt die Datenbank nicht.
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

// Run legt jetzt eine Sicherung an, hält das Ergebnis fest und kopiert sie ins
// zweite Ziel. Dessen Fehler steht nur im Status.
func (s *Service) Run(ctx context.Context) error {
	_, _, err := s.backup(ctx)
	return err
}

// backup liefert zusätzlich den Fehlertext des zweiten Ziels.
func (s *Service) backup(ctx context.Context) (Result, string, error) {
	res, p, err := s.primary(ctx)
	if s.SecondDir == "" || p.name == "" {
		return res, "", err
	}
	// Ohne Sperre: Ein hängendes Netzlaufwerk hält sonst alles andere auf.
	return res, s.copySecond(ctx, p.name, p.keep, p.mayPrune), err
}

// primaryRun beschreibt eine angelegte Sicherung im Hauptziel.
type primaryRun struct {
	name     string
	keep     int
	mayPrune bool // alte Sicherungen dürfen weichen
}

// primary legt die Sicherung im Hauptziel an. Ist nur ihr Eintrag im Status
// gescheitert, kommt sie zusammen mit errNotRecorded zurück.
func (s *Service) primary(ctx context.Context) (Result, primaryRun, error) {
	var none primaryRun
	unlock, err := s.lock()
	if err != nil {
		return Result{}, none, err
	}
	defer unlock()
	s.running.Store(true)
	defer s.running.Store(false)

	set, res, err := s.store.load(ctx)
	if err != nil {
		return Result{}, none, err
	}
	now, before := s.now(), res
	// Der Versuch zählt schon vorher als gescheitert: Beendet er den Server (zu
	// wenig Speicher), wiederholte ihn sonst jeder Neustart.
	res.fail(now, "Die Sicherung wurde nicht beendet (Pistonary wurde währenddessen beendet).")
	if err := s.store.saveResult(ctx, res); err != nil {
		log.Printf("Sicherung: Beginn nicht gespeichert: %v", err)
	}

	c, err := create(ctx, createOpts{dataDir: s.DataDir, dir: s.Dir(), prefix: prefixBackup, version: s.Version, now: now})
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			// Herunterfahren ist kein Fehlschlag.
			if e := s.store.saveResult(context.WithoutCancel(ctx), before); e != nil {
				log.Printf("Sicherung: Abbruch nicht gespeichert: %v", e)
			}
			return before, none, err
		}
		log.Printf("Sicherung fehlgeschlagen: %v", err)
		if c.name != "" {
			res.Own = append(res.Own, c.name)
		}
		res.Error = publicError(err)
		if e := s.store.saveResult(ctx, res); e != nil {
			return res, none, errors.Join(errNotRecorded, e, err)
		}
		return res, none, err
	}

	var warnings []string
	if n := len(c.manifest.MissingImages); n > 0 {
		warnings = append(warnings, fmt.Sprintf("%d Bild(er) fehlen auf der Festplatte und sind nicht in der Sicherung.", n))
	}
	if c.note != "" {
		warnings = append(warnings, c.note)
	}
	mayPrune := c.usable && res.plausible(c.manifest.Counts, now)
	switch {
	case !c.usable:
		warnings = append(warnings, "Ältere Sicherungen werden so lange nicht gelöscht.")
	case !mayPrune:
		warnings = append(warnings, fmt.Sprintf("Es sind deutlich weniger Benutzer oder Fahrzeuge gespeichert als zuvor. "+
			"Ältere Sicherungen werden deshalb bis zum %s nicht gelöscht.", res.HoldUntil.In(s.Location).Format("02.01.2006")))
	}
	at := now.UTC()
	res.LastSuccess, res.File, res.Size = &at, c.name, c.size
	res.Error, res.FailDay, res.Failures, res.Warning = "", "", 0, strings.Join(warnings, " ")
	res.Own = append(res.Own, c.name)
	var gone []string
	if left, err := present(s.Dir(), res.Own); err == nil {
		gone, res.Own = without(res.Own, left), left
	}
	log.Printf("Sicherung %s angelegt (%d Bytes)", c.name, c.size)
	run := primaryRun{name: c.name, keep: set.Keep, mayPrune: mayPrune}
	if err := s.store.saveResult(ctx, res, gone...); err != nil {
		// Ohne Eintrag folgt bald die nächste Sicherung. Sie darf keine verdrängen.
		run.mayPrune = false
		return res, run, errors.Join(errNotRecorded, err)
	}
	if mayPrune {
		pruneOwn(s.Dir(), res.Own, set.Keep, c.name)
		pruneSafety(s.Dir(), preUpdateName, "")
		pruneSafety(s.Dir(), preImportName, "")
	}
	return res, run, nil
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
	SecondError  string         `json:"secondError"`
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
	second := secondState{}
	if s.SecondDir != "" {
		if second, err = s.store.loadSecond(ctx); err != nil {
			return Status{}, err
		}
		if second.Error == msgUnfinish && s.copying.Load() {
			second.Error = "" // läuft gerade
		}
	}
	res.Own = nil // nur intern
	if s.running.Load() {
		res.Error = "" // ein laufender Versuch ist vorsorglich als gescheitert vermerkt
	}
	st := Status{Settings: set, Result: res, Running: s.running.Load(), SecondTarget: s.SecondDir != "", SecondError: second.Error,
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
