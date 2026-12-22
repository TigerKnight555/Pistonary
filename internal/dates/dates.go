// Package dates prüft Kalenderdaten, die vom Benutzer oder aus einem Import kommen.
package dates

import (
	"fmt"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// Wie viele Jahre nach dem laufenden ein Datum höchstens liegen darf.
const (
	NextYear = 1  // erfasste Vorgänge
	Due      = 20 // Fälligkeiten und Vormerkungen
)

const minYear = 1900

var now = time.Now

// latest ist der letzte erlaubte Tag: der 31.12. des Jahres in years Jahren.
func latest(years int) time.Time {
	return time.Date(now().Year()+years, 12, 31, 0, 0, 0, 0, time.UTC)
}

// InRange meldet, ob s ein Datum JJJJ-MM-TT ab 1900 und bis Ende des Jahres in
// years Jahren ist.
func InRange(s string, years int) bool {
	t, err := time.Parse(time.DateOnly, s)
	return err == nil && t.Year() >= minYear && !t.After(latest(years))
}

// Check liefert wie InRange, aber als Meldung für den Benutzer; what ist der
// Satzanfang, z. B. "Das Kaufdatum".
func Check(what, s string, years int) error {
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return apperr.Invalid(what + " muss im Format JJJJ-MM-TT angegeben werden.")
	}
	if !InRange(s, years) {
		return apperr.Invalid(fmt.Sprintf("%s muss zwischen dem 01.01.%d und dem %s liegen.",
			what, minYear, latest(years).Format("02.01.2006")))
	}
	return nil
}
