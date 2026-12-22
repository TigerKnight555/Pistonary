package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/storage"
)

// Eine anstehende Wiederherstellung liegt unter <Daten>/restore:
//
//	pending.json   Marker mit Fortschritt
//	staged-*/      geprüfter neuer Stand
//	old/           beiseite gelegter alter Stand
//	result.json    Ausgang der letzten Wiederherstellung
//
// ApplyPending läuft vor dem Öffnen der Datenbank. Jeder Schritt ist ein
// Umbenennen; der Marker sagt, in welche Richtung nach einem Abbruch
// weitergearbeitet wird. So bleibt immer entweder der alte oder der neue Stand
// vollständig erhalten.

const (
	phaseStart    = ""         // noch nichts verschoben
	phaseOld      = "old"      // alten Stand beiseite legen
	phaseNew      = "new"      // neuen Stand einsetzen
	phaseRollback = "rollback" // alten Stand zurückholen
	phaseDone     = "done"     // nur noch aufräumen
)

type marker struct {
	Staged string          `json:"staged"` // Ordnername unter restore/
	Phase  string          `json:"phase"`
	Had    map[string]bool `json:"had,omitempty"` // was vorher vorhanden war
	Error  string          `json:"error,omitempty"`
}

// RestoreResult ist der Ausgang der letzten Wiederherstellung.
type RestoreResult struct {
	At      time.Time `json:"at"`
	OK      bool      `json:"ok"`
	Message string    `json:"message"`
}

// items ist der Stand, den eine Wiederherstellung ersetzt. -wal und -shm
// gehören zur alten Datenbank und werden nur beiseite gelegt.
var items = []string{dbName, dbName + "-wal", dbName + "-shm", "uploads"}

// Für Tests: rename simuliert Fehler, step Abbrüche.
var (
	rename = os.Rename
	step   = func(string) {}
)

func restoreDir(dataDir string) string { return filepath.Join(dataDir, "restore") }
func markerPath(dataDir string) string { return filepath.Join(restoreDir(dataDir), "pending.json") }

// Pending meldet, ob eine Wiederherstellung noch nicht abgeschlossen ist.
func Pending(dataDir string) bool {
	_, err := os.Stat(markerPath(dataDir))
	return !errors.Is(err, fs.ErrNotExist)
}

func writeMarker(dataDir string, m marker) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := writeAtomic(markerPath(dataDir), b); err != nil {
		return err
	}
	step("marker:" + m.Phase)
	return nil
}

func readRestoreResult(dataDir string) *RestoreResult {
	b, err := os.ReadFile(filepath.Join(restoreDir(dataDir), "result.json"))
	if err != nil {
		return nil
	}
	var r RestoreResult
	if err := json.Unmarshal(b, &r); err != nil {
		return nil
	}
	return &r
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// move benennt um und sichert beide Ordner.
func move(from, to string) error {
	if err := rename(from, to); err != nil {
		return err
	}
	step("move:" + filepath.Base(filepath.Dir(from)) + "/" + filepath.Base(from))
	return errors.Join(syncDir(filepath.Dir(from)), syncDir(filepath.Dir(to)))
}

// ApplyPending spielt eine bestätigte Wiederherstellung ein, falls eine
// ansteht. Scheitert das Einspielen, kommt der alte Stand zurück und der Fehler
// steht in result.json. Ein Rückgabefehler heißt: Die Datenbank darf nicht
// geöffnet werden.
func ApplyPending(dataDir string) error {
	b, err := os.ReadFile(markerPath(dataDir))
	if errors.Is(err, fs.ErrNotExist) {
		cleanRestoreDir(dataDir)
		return nil
	}
	if err != nil {
		return err
	}
	var m marker
	if err := json.Unmarshal(b, &m); err != nil || m.Staged != filepath.Base(m.Staged) {
		return fmt.Errorf("Marker der Wiederherstellung ist unlesbar (%s)", markerPath(dataDir))
	}
	staged := filepath.Join(restoreDir(dataDir), m.Staged)
	old := filepath.Join(restoreDir(dataDir), "old")

	if m.Phase != phaseRollback && m.Phase != phaseDone {
		if err := forward(dataDir, staged, old, &m); err != nil {
			log.Printf("Wiederherstellung fehlgeschlagen, alter Stand wird zurückgeholt: %v", err)
			m.Error = publicError(err)
			if m.Phase == phaseStart {
				// Noch nichts verschoben.
				return finish(dataDir, m, staged, old)
			}
			m.Phase = phaseRollback
			if err := writeMarker(dataDir, m); err != nil {
				return err
			}
		}
	}
	if m.Phase == phaseRollback {
		if err := rollback(dataDir, old, m); err != nil {
			return fmt.Errorf("alten Stand zurückholen: %w", err)
		}
	}
	return finish(dataDir, m, staged, old)
}

func forward(dataDir, staged, old string, m *marker) error {
	if m.Phase == phaseStart {
		if !exists(filepath.Join(staged, dbName)) || !exists(filepath.Join(staged, "uploads")) {
			return errors.New("der geprüfte Stand ist nicht mehr vorhanden")
		}
		if err := os.RemoveAll(old); err != nil {
			return err
		}
		if err := os.MkdirAll(old, 0o700); err != nil {
			return err
		}
		m.Had = map[string]bool{}
		for _, item := range items {
			m.Had[item] = exists(filepath.Join(dataDir, item))
		}
		next := *m
		next.Phase = phaseOld
		if err := writeMarker(dataDir, next); err != nil {
			return err
		}
		*m = next
	}
	if m.Phase == phaseOld {
		for _, item := range items {
			from, to := filepath.Join(dataDir, item), filepath.Join(old, item)
			if m.Had[item] && !exists(to) && exists(from) {
				if err := move(from, to); err != nil {
					return err
				}
			}
		}
		next := *m
		next.Phase = phaseNew
		if err := writeMarker(dataDir, next); err != nil {
			return err
		}
		*m = next
	}
	for _, item := range []string{"uploads", dbName} {
		if from := filepath.Join(staged, item); exists(from) {
			if err := move(from, filepath.Join(dataDir, item)); err != nil {
				return err
			}
		}
	}
	// storage.Open legte sonst eine leere Datenbank an.
	if !exists(filepath.Join(dataDir, dbName)) {
		return errors.New("die wiederhergestellte Datenbank fehlt")
	}
	// Migrationen sofort anwenden: Scheitern sie, ist der alte Stand noch da.
	db, err := storage.Open(filepath.Join(dataDir, dbName))
	if err != nil {
		return err
	}
	if err := db.Close(); err != nil {
		return err
	}
	step("opened")
	next := *m
	next.Phase = phaseDone
	if err := writeMarker(dataDir, next); err != nil {
		return err
	}
	*m = next
	return nil
}

func rollback(dataDir, old string, m marker) error {
	for _, item := range items {
		current, previous := filepath.Join(dataDir, item), filepath.Join(old, item)
		// Liegt nichts in old/, steht das Original noch (oder wieder) am Platz.
		if m.Had[item] && !exists(previous) {
			continue
		}
		if err := os.RemoveAll(current); err != nil {
			return err
		}
		step("removed:" + item)
		if m.Had[item] {
			if err := move(previous, current); err != nil {
				return err
			}
		}
	}
	return nil
}

func finish(dataDir string, m marker, staged, old string) error {
	res := RestoreResult{At: time.Now().UTC(), OK: m.Error == "", Message: "Sicherung wiederhergestellt."}
	if !res.OK {
		res.Message = "Wiederherstellung fehlgeschlagen, der bisherige Stand wurde behalten: " + m.Error
	}
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(restoreDir(dataDir), "result.json"), b); err != nil {
		return err
	}
	step("result")
	if err := os.Remove(markerPath(dataDir)); err != nil {
		return err
	}
	step("unmarked")
	if err := syncDir(restoreDir(dataDir)); err != nil {
		return err
	}
	log.Print(res.Message)
	cleanRestoreDir(dataDir)
	return nil
}

// cleanRestoreDir entfernt ohne Marker alles außer result.json.
func cleanRestoreDir(dataDir string) {
	entries, err := os.ReadDir(restoreDir(dataDir))
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Name() == "result.json" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(restoreDir(dataDir), e.Name())); err != nil {
			log.Printf("Reste der Wiederherstellung löschen: %v", err)
		}
	}
}
