package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"
)

// Die Sperrdatei im Datenordner regelt, wer die Daten benutzt: Server und Import
// halten sie geteilt, das Einspielen einer Wiederherstellung braucht sie allein.
// Das Betriebssystem gibt sie frei, sobald der Prozess endet; die Datei bleibt
// liegen. Ältere Versionen kennen sie nicht, darum prüft inUse zusätzlich die
// Datenbank selbst.
const lockName = "pistonary.lock"

var errLocked = errors.New("gesperrt")

// lockWait: so lange wartet ein Start darauf, dass der vorige Prozess endet.
var lockWait = 10 * time.Second

func lockData(dataDir string, exclusive bool, wait time.Duration) (release func(), err error) {
	path := filepath.Join(dataDir, lockName)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if errors.Is(err, fs.ErrPermission) {
		f, err = os.Open(path) // von root angelegt; Lesen genügt zum Sperren
	}
	if err != nil {
		return nil, err
	}
	for end := time.Now().Add(wait); ; time.Sleep(50 * time.Millisecond) {
		err := tryLock(f, exclusive)
		if err == nil {
			return func() { f.Close() }, nil
		}
		if !errors.Is(err, errLocked) || !time.Now().Before(end) {
			f.Close()
			return nil, err
		}
	}
}

// Share meldet an, dass dieser Prozess die Daten benutzt, und schließt damit das
// Einspielen einer Wiederherstellung aus. release gehört hinter das Schließen
// der Datenbank.
func Share(dataDir string) (release func(), err error) {
	release, err = lockData(dataDir, false, lockWait)
	if errors.Is(err, errLocked) {
		return nil, errors.New("gerade wird eine Sicherung wiederhergestellt; bitte warten und erneut versuchen")
	}
	if err != nil {
		// Ohne Sperren (Dateisystem kann es nicht) geht der Betrieb weiter; das
		// Einspielen verweigert sich dann seinerseits.
		log.Printf("Sperrdatei: %v", err)
		return func() {}, nil
	}
	return release, nil
}

// Prepare läuft beim Serverstart vor dem Öffnen der Datenbank: Es spielt eine
// bestätigte Wiederherstellung ein und hält danach die geteilte Sperre.
func Prepare(dataDir string) (release func(), err error) {
	wait := time.Duration(0)
	if Pending(dataDir) {
		wait = lockWait
	}
	unlock, err := lockData(dataDir, true, wait)
	if err == nil {
		err = ApplyPending(dataDir)
		unlock()
		if err != nil {
			return nil, err
		}
	} else if !errors.Is(err, errLocked) {
		log.Printf("Sperrdatei: %v", err)
	}
	if release, err = Share(dataDir); err != nil {
		return nil, err
	}
	// Steht hier noch etwas an, benutzt ein anderer Prozess die Daten.
	if err := dropBlocked(dataDir); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// dropBlocked verwirft unter der geteilten Sperre eine Wiederherstellung, die
// nicht eingespielt werden konnte, damit sie nicht irgendwann später kommt.
func dropBlocked(dataDir string) error {
	m, err := readMarker(dataDir)
	if err != nil || m == nil {
		return err
	}
	switch m.Phase {
	case phaseDone:
		return nil // Der neue Stand ist vollständig, nur das Aufräumen fehlt.
	case phaseStart:
		newApplier(dataDir, *m).giveUp("Ein anderer Prozess benutzt die Daten.")
		return nil
	}
	return fmt.Errorf("eine Wiederherstellung ist erst halb eingespielt, aber ein anderer Prozess benutzt %s; bitte alle Pistonary-Prozesse beenden und neu starten", dataDir)
}
