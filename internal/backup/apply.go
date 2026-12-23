package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/storage"
)

// Eine anstehende Wiederherstellung liegt unter <Daten>/restore:
//
//	pending.json   Marker mit Fortschritt
//	rollback.json  vorbereiteter Marker für den Rückweg
//	staged-*/      geprüfter neuer Stand
//	old/           beiseite gelegter alter Stand
//	result.json    Ausgang der letzten Wiederherstellung
//
// ApplyPending läuft vor dem Öffnen der Datenbank. Jeder Schritt ist ein
// Umbenennen; der Marker sagt, in welche Richtung nach einem Abbruch
// weitergearbeitet wird. So bleibt immer entweder der alte oder der neue Stand
// vollständig erhalten. Umbenennen und Löschen brauchen keinen Speicherplatz;
// alles, was welchen braucht, darf scheitern.

// RestoreResult ist der Ausgang der letzten Wiederherstellung.
type RestoreResult struct {
	At      time.Time `json:"at"`
	OK      bool      `json:"ok"`
	Message string    `json:"message"`
}

// Für Tests: rename und writeFile simulieren Fehler, step Abbrüche, clock die Uhr.
var (
	rename    = os.Rename
	mkdir     = os.Mkdir
	writeFile = writeAtomic
	step      = func(string) {}
	clock     = time.Now
)

const uploadsDir = "uploads"

// maxAttempts: Beendet das Einspielen den Server so oft (etwa zu wenig
// Speicher), kommt der alte Stand zurück.
const maxAttempts = 3

// dbFiles gehören zusammen. -wal und -shm werden nur beiseite gelegt.
var dbFiles = []string{dbName, dbName + "-wal", dbName + "-shm"}

func resultPath(dataDir string) string { return filepath.Join(restoreDir(dataDir), "result.json") }

func readRestoreResult(dataDir string) *RestoreResult {
	b, err := os.ReadFile(resultPath(dataDir))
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
// steht in result.json. Ein Rückgabefehler heißt: Es liegt kein vollständiger
// Stand am Platz, die Datenbank darf nicht geöffnet werden.
//
// Der Aufrufer hält die exklusive Sperre.
func ApplyPending(dataDir string) error {
	m, err := readMarker(dataDir)
	if err != nil {
		return err
	}
	if m == nil {
		cleanRestoreDir(dataDir)
		return nil
	}
	return newApplier(dataDir, *m).run()
}

type applier struct {
	dataDir, staged, old string
	m                    marker
	resumed              bool // ein früherer Lauf wurde unterbrochen
}

func newApplier(dataDir string, m marker) *applier {
	return &applier{
		dataDir: dataDir,
		staged:  filepath.Join(restoreDir(dataDir), m.Staged),
		old:     filepath.Join(restoreDir(dataDir), "old"),
		m:       m,
		resumed: m.Phase != phaseStart,
	}
}

// items ist der Stand, den die Wiederherstellung ersetzt.
func (a *applier) items() []string {
	if a.m.KeepUploads {
		return dbFiles
	}
	return append(dbFiles[:len(dbFiles):len(dbFiles)], uploadsDir)
}

func (a *applier) current(item string) string  { return filepath.Join(a.dataDir, item) }
func (a *applier) previous(item string) string { return filepath.Join(a.old, item) }

// enter hält den nächsten Abschnitt fest; erst danach gilt er.
func (a *applier) enter(phase string) error {
	next := a.m
	next.Phase = phase
	if err := writeMarker(a.dataDir, next); err != nil {
		return err
	}
	a.m = next
	return nil
}

func (a *applier) run() error {
	if a.m.Phase != phaseRollback && a.m.Phase != phaseDone {
		var err error
		if a.resumed {
			err = a.countAttempt()
		}
		if err == nil {
			err = a.forward()
		}
		if err != nil {
			log.Printf("Wiederherstellung fehlgeschlagen, der alte Stand bleibt: %v", err)
			if a.m.Phase == phaseStart {
				a.giveUp(publicError(err))
				return nil
			}
			a.m.Error = publicError(err)
			if err := a.turnBack(); err != nil {
				return fmt.Errorf("Rückweg der Wiederherstellung nicht gespeichert, nächster Start versucht es erneut: %w", err)
			}
		}
	}
	if a.m.Phase == phaseRollback {
		if err := a.rollback(); err != nil {
			return fmt.Errorf("alten Stand zurückholen: %w", err)
		}
	}
	a.finish()
	return nil
}

// countAttempt zählt einen erneuten Lauf. Lässt sich das nicht speichern, geht
// es trotzdem weiter.
func (a *applier) countAttempt() error {
	if a.m.Attempts >= maxAttempts {
		return apperr.Invalid("Das Einspielen wurde dreimal abgebrochen (etwa wegen zu wenig Arbeitsspeicher).")
	}
	a.m.Attempts++
	if err := writeJSON(markerPath(a.dataDir), a.m); err != nil {
		log.Printf("Wiederherstellung: Versuch nicht gezählt: %v", err)
	}
	return nil
}

// giveUp beendet eine Wiederherstellung, von der noch nichts eingespielt ist.
func (a *applier) giveUp(reason string) {
	a.m.Error = reason
	a.finish()
}

// turnBack macht den Rückweg dauerhaft, notfalls mit dem vorbereiteten Marker.
func (a *applier) turnBack() error {
	err := a.enter(phaseRollback)
	if err == nil {
		return nil
	}
	if e := rename(preparedPath(a.dataDir), markerPath(a.dataDir)); e != nil {
		return errors.Join(err, e)
	}
	if e := syncDir(restoreDir(a.dataDir)); e != nil {
		return errors.Join(err, e)
	}
	a.m.Phase = phaseRollback
	step("prepared")
	return nil
}

// outdated nennt den Grund, warum eine Vormerkung nicht mehr gilt.
func (a *applier) outdated() string {
	if age := clock().Sub(a.m.CreatedAt); age > markerTTL || age < -markerTTL {
		return "Die Bestätigung ist älter als eine Stunde."
	}
	ctx, path := context.Background(), a.current(dbName)
	if inUse(ctx, path) {
		return "Ein anderer Prozess benutzt die Datenbank."
	}
	if a.m.Fingerprint != "" {
		if now, err := fingerprint(ctx, path); err != nil || now != a.m.Fingerprint {
			return "Die Daten wurden nach der Bestätigung noch geändert."
		}
	}
	return ""
}

func (a *applier) forward() error {
	if a.m.Phase == phaseStart {
		if err := a.begin(); err != nil {
			return err
		}
	}
	if err := a.rescueUnexpected(); err != nil {
		return err
	}
	if a.m.Phase == phaseOld {
		for _, item := range a.items() {
			from, to := a.current(item), a.previous(item)
			if a.m.Had[item] && !exists(to) && exists(from) {
				if err := move(from, to); err != nil {
					return err
				}
			}
		}
		if err := a.enter(phaseNew); err != nil {
			return err
		}
	}
	// Die Datenbank kommt zuletzt: Liegt sie am Platz, ist der Stand vollständig.
	for _, item := range []string{uploadsDir, dbName} {
		if from := filepath.Join(a.staged, item); exists(from) {
			if err := move(from, a.current(item)); err != nil {
				return err
			}
		}
	}
	// storage.Open legte sonst eine leere Datenbank an.
	if !exists(a.current(dbName)) {
		return errors.New("die wiederhergestellte Datenbank fehlt")
	}
	// Migrationen sofort anwenden: Scheitern sie, ist der alte Stand noch da.
	db, err := storage.Open(a.current(dbName))
	if err != nil {
		return err
	}
	err = store{db.DB}.put(context.Background(), a.m.Settings)
	if err == nil {
		err = afterRestore(context.Background(), db.DB)
	}
	if err := errors.Join(err, db.Close()); err != nil {
		return err
	}
	step("opened")
	return a.enter(phaseDone)
}

// afterRestore passt den zurückgeholten Stand an die Gegenwart an: Kalender-
// Adressen verfallen wie Sitzungen (eine widerrufene käme sonst zurück), und die
// Discord-Erinnerungen übernehmen den Stand still, statt alles erneut zu melden.
func afterRestore(ctx context.Context, db *sql.DB) error {
	for _, q := range []string{`DELETE FROM calendar_feeds`, `UPDATE discord_reminders SET rebaseline = 1`} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

// begin prüft die Vormerkung und bereitet alles vor, was Platz braucht. Bis zum
// Marker am Ende ist noch nichts verschoben.
func (a *applier) begin() error {
	if reason := a.outdated(); reason != "" {
		return apperr.Invalid(reason)
	}
	if !exists(filepath.Join(a.staged, dbName)) || exists(filepath.Join(a.staged, uploadsDir)) == a.m.KeepUploads {
		return apperr.Invalid("Der geprüfte Stand ist nicht mehr vorhanden.")
	}
	if err := os.RemoveAll(a.old); err != nil {
		return err
	}
	if err := os.MkdirAll(a.old, 0o700); err != nil {
		return err
	}
	// Jetzt anlegen, solange noch nichts verschoben ist: Später könnte dafür der
	// Platz fehlen.
	a.m.Rescue, a.m.Attempts = a.rescueName(), 1
	if err := mkdir(a.current(a.m.Rescue), 0o700); err != nil {
		return err
	}
	a.m.Had = map[string]bool{}
	for _, item := range a.items() {
		a.m.Had[item] = exists(a.current(item))
	}
	back := a.m
	back.Phase, back.Error = phaseRollback, "Beim Einspielen trat ein Fehler auf, Details im Server-Protokoll."
	if err := writeJSON(preparedPath(a.dataDir), back); err != nil {
		return err
	}
	return a.enter(phaseOld)
}

// rescueUnexpected: Liegt am Platz etwas, obwohl der alte Stand schon beiseite
// und der neue noch nicht eingesetzt ist, hat es ein anderes Programm angelegt
// (etwa eine ältere Version nach einem Abbruch). Es wird aufgehoben.
func (a *applier) rescueUnexpected() error {
	for item, files := range map[string][]string{dbName: dbFiles, uploadsDir: {uploadsDir}} {
		if !exists(a.current(item)) || !exists(filepath.Join(a.staged, item)) ||
			(a.m.Phase == phaseOld && a.m.Had[item] && !exists(a.previous(item))) {
			continue
		}
		for _, f := range files {
			if err := a.keepAside(f); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *applier) rescueName() string {
	base := "rettung-" + clock().Format(stampLayout)
	name := base
	for i := 2; exists(a.current(name)); i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

// keepAside verschiebt item in den Rettungsordner, ohne dort etwas zu ersetzen.
func (a *applier) keepAside(item string) error {
	if !exists(a.current(item)) {
		return nil
	}
	if a.m.Rescue == "" {
		a.m.Rescue = a.rescueName()
	}
	dir := a.current(a.m.Rescue)
	if !exists(dir) {
		if err := mkdir(dir, 0o700); err != nil {
			return err
		}
	}
	to := filepath.Join(dir, item)
	for i := 2; exists(to); i++ {
		to = filepath.Join(dir, fmt.Sprintf("%s-%d", item, i))
	}
	log.Printf("Wiederherstellung: unerwartet vorhanden, nach %s verschoben: %s", dir, item)
	return move(a.current(item), to)
}

// clear räumt den Platz für den alten Stand. Nach einem Abbruch kann dort etwas
// anderes liegen als das, was wir eingesetzt haben: dann aufheben statt löschen.
func (a *applier) clear(item string) error {
	if a.resumed {
		return a.keepAside(item)
	}
	if err := os.RemoveAll(a.current(item)); err != nil {
		return err
	}
	step("removed:" + item)
	return nil
}

// rollback ist wiederholbar. Fehlt old/, ist er schon fertig.
func (a *applier) rollback() error {
	if !exists(a.old) {
		return nil
	}
	// Steht die alte Datenbank (wieder) am Platz, gehören -wal und -shm zu ihr.
	dbBack := a.m.Had[dbName] && !exists(a.previous(dbName))
	for _, item := range a.items() {
		if exists(a.previous(item)) || (!a.m.Had[item] && !(dbBack && item != uploadsDir)) {
			if err := a.clear(item); err != nil {
				return err
			}
		}
	}
	for _, item := range a.items() {
		if exists(a.previous(item)) {
			if err := move(a.previous(item), a.current(item)); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(a.old); err != nil {
		log.Printf("Wiederherstellung abschließen: %v", err)
	}
	step("restored")
	return syncDir(restoreDir(a.dataDir))
}

// finish läuft nur, wenn ein vollständiger Stand am Platz liegt. Darum hält kein
// Fehler hier den Start auf. Ein liegen gebliebener Marker schadet nicht: Bei
// "done" wird nur aufgeräumt, beim Rückweg fehlt old/, am Anfang fehlt staged.
func (a *applier) finish() {
	note := func(err error) {
		if err != nil {
			log.Printf("Wiederherstellung abschließen: %v", err)
		}
	}
	ok := a.m.Error == ""
	if ok {
		note(a.carryTrash())
	}
	// Zuerst Platz schaffen.
	note(os.RemoveAll(a.staged))
	if a.m.Phase == phaseDone {
		note(os.RemoveAll(a.old))
	}
	step("freed")

	res := RestoreResult{At: clock().UTC(), OK: ok, Message: "Sicherung wiederhergestellt."}
	if !ok {
		res.Message = "Wiederherstellung fehlgeschlagen, der bisherige Stand wurde behalten: " + a.m.Error
	} else if a.m.Safety != "" {
		res.Message += " Der vorherige Stand liegt in " + a.m.Safety + "."
		if a.m.Note != "" {
			res.Message += " Achtung zu dieser Kopie: " + a.m.Note
		}
	}
	// Ein leerer Rettungsordner verschwindet, ein benutzter lässt sich nicht löschen.
	if dir := a.current(a.m.Rescue); a.m.Rescue != "" && os.Remove(dir) != nil && exists(dir) {
		res.Message += " Unerwartet vorhandene Dateien liegen im Datenordner unter " + a.m.Rescue + "."
	}
	note(writeJSON(resultPath(a.dataDir), res))
	step("result")
	note(dropMarker(a.dataDir))
	step("unmarked")
	log.Print(res.Message)
	if ok {
		pruneSafety(filepath.Join(a.dataDir, "backups"), preRestoreName, a.m.Safety)
	}
	if !Pending(a.dataDir) {
		cleanRestoreDir(a.dataDir)
	}
}

// carryTrash nimmt den Papierkorb der Bilder in den neuen Stand mit; Sicherungen
// enthalten ihn nicht.
func (a *applier) carryTrash() error {
	from, to := filepath.Join(a.previous(uploadsDir), ".trash"), filepath.Join(a.current(uploadsDir), ".trash")
	if !exists(from) || exists(to) {
		return nil
	}
	return move(from, to)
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
