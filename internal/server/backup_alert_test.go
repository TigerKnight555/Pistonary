package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/backup"
)

func TestBackupAlerts(t *testing.T) {
	k := newKomfort(t)
	ok := time.Date(2026, 1, 2, 2, 30, 0, 0, time.Local)
	h := backup.Health{Known: true, LastSuccess: &ok}
	k.r.Backup = func(context.Context) (backup.Health, error) { return h, nil }
	k.setup(t)
	k.tick(t) // Übersicht nach dem Einrichten
	next := func() []string {
		t.Helper()
		k.now = k.now.AddDate(0, 0, 1)
		return k.tick(t)
	}
	none := func(what string, got []string) {
		t.Helper()
		if len(got) != 0 {
			t.Fatalf("%s: %q", what, got)
		}
	}
	one := func(what string, got []string, parts ...string) {
		t.Helper()
		if len(got) != 1 {
			t.Fatalf("%s: %q", what, got)
		}
		for _, p := range parts {
			if !strings.Contains(got[0], p) {
				t.Fatalf("%s: %q fehlt in %q", what, p, got[0])
			}
		}
	}
	none("alles gut", next())

	h.SecondError = "Das zweite Ziel ist nicht erreichbar."
	none("heute schon geprüft", k.tick(t))
	one("NAS aus", next(), "fehlgeschlagen", "zweite Ziel", "nicht erreichbar", "02.01.2026, 02:30")
	none("dieselbe Minute", k.tick(t))
	for range 6 {
		none("schon gemeldet", next())
	}
	one("nach einer Woche", next(), "fehlgeschlagen")
	h.Error = "Kein Platz."
	one("kommt hinzu", next(), "auf dem Server", "Kein Platz")

	// In Arbeit: nichts melden und später am Tag erneut prüfen.
	h = backup.Health{LastSuccess: &ok}
	none("in Arbeit", next())
	h.Known = true
	one("wieder gut", k.tick(t), "keinen Fehler mehr")
	none("bleibt gut", next())

	// Discord nicht erreichbar: in einer Stunde erneut, nicht jede Minute.
	h.Error = "x"
	k.d.answer(500)
	next()
	k.d.answer(0)
	none("sofort erneut", k.tick(t))
	k.now = k.now.Add(61 * time.Minute)
	one("eine Stunde später", k.tick(t), "fehlgeschlagen")

	// Lässt sich nichts vermerken (Platte voll), geht die Meldung genau einmal hinaus.
	h.Error, h.SecondError = "", ""
	one("wieder gut", next(), "keinen Fehler mehr")
	h.Error = "Kein Platz."
	k.now = k.now.AddDate(0, 0, 1)
	if _, err := k.db.Exec(`UPDATE discord_reminders SET last_run_day = ?`, k.day(0)); err != nil {
		t.Fatal(err)
	}
	k.db.Exec(`CREATE TRIGGER broken BEFORE UPDATE ON discord_reminders BEGIN SELECT RAISE(ABORT, 'voll'); END`)
	one("Platte voll", k.tick(t), "Kein Platz")
	k.now = k.now.Add(2 * time.Hour)
	none("Platte voll, später", k.tick(t))
	k.db.Exec(`DROP TRIGGER broken`)

	// Abgewählt oder kein Administrator: nichts. Fehlt das Feld, bleibt die Wahl.
	expect(t, k.h, "PUT", "/api/reminders", j{"backup": false, "time": "08:00"}, k.a, 200)
	if got := expect(t, k.h, "PUT", "/api/reminders", j{"time": "08:00"}, k.a, 200); !strings.Contains(got, `"backup":false`) {
		t.Fatalf("Auswahl vergessen: %s", got)
	}
	none("abgewählt", next())
	expect(t, k.h, "PUT", "/api/reminders", j{"backup": true, "time": "08:00"}, k.a, 200)
	k.db.Exec(`UPDATE users SET is_admin = 0`)
	none("kein Administrator", next())
	k.db.Exec(`UPDATE users SET is_admin = 1`)
	one("wieder Administrator", k.tick(t), "Kein Platz")
}
