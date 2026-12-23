package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/storage"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

type undoEnv struct {
	t     *testing.T
	h     http.Handler
	db    *storage.DB
	a     []*http.Cookie
	base  string
	types map[string]int64
}

func newUndoEnv(t *testing.T) *undoEnv {
	db := storagetest.Open(t)
	h := New(Deps{DB: db, Config: config.Config{AllowSignup: true, DataDir: t.TempDir()}})
	a := register(t, h, "a@example.org")
	return &undoEnv{t, h, db, a, fmt.Sprintf("/api/cars/%d", newCar(t, h, a, nil)), maintTypes(t, h, a)}
}

func (e *undoEnv) create(path string, body j) int64 {
	e.t.Helper()
	var v struct{ ID int64 }
	json.Unmarshal([]byte(expect(e.t, e.h, "POST", e.base+path, body, e.a, 201)), &v)
	return v.ID
}

func (e *undoEnv) remove(path string) string {
	e.t.Helper()
	rec := httpxtest.Call(e.t, e.h, "DELETE", path, j{}, e.a)
	if rec.Code != 204 || rec.Header().Get("X-Undo-Token") == "" {
		e.t.Fatalf("DELETE %s: %d %s", path, rec.Code, rec.Body)
	}
	return "/api/undo/" + rec.Header().Get("X-Undo-Token")
}

func (e *undoEnv) exec(query string, args ...any) {
	e.t.Helper()
	if _, err := e.db.Exec(query, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *undoEnv) count(query string, args ...any) (n int) {
	e.t.Helper()
	if err := e.db.QueryRow(query, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestUndoFailureKeepsEntry(t *testing.T) {
	e := newUndoEnv(t)
	undo := e.remove(fmt.Sprintf("/api/todos/%d", e.create("/todos", j{"title": "Rost"})))
	e.exec(`CREATE TRIGGER broken BEFORE INSERT ON todos BEGIN SELECT RAISE(ROLLBACK, 'kaputt'); END`)
	rec := httpxtest.Call(t, e.h, "POST", undo, j{}, e.a)
	if rec.Code < 400 || strings.Contains(rec.Body.String(), "nicht mehr rückgängig") {
		t.Fatalf("Fehlschlag: %d %s", rec.Code, rec.Body)
	}
	e.exec(`DROP TRIGGER broken`)
	expect(t, e.h, "POST", undo, j{}, e.a, 204)
	// Ging die Antwort verloren, ist die Wiederholung ebenfalls ein Erfolg.
	expect(t, e.h, "POST", undo, j{}, e.a, 204)
	if n := e.count(`SELECT COUNT(*) FROM todos`); n != 1 {
		t.Errorf("Vormerkungen: %d", n)
	}
}

func TestUndoOptionalReferenceGone(t *testing.T) {
	e := newUndoEnv(t)
	oil := e.types["oil_change"]
	tire := e.create("/tires", j{"name": "Winter", "season": "winter"})
	visit := e.create("/visits", j{"date": "2026-04-01",
		"items": []j{{"typeId": e.types["tire_change"], "tireSeason": "winter", "tireSetId": tire}}})
	undos := []string{
		e.remove(fmt.Sprintf("/api/todos/%d", e.create("/todos", j{"title": "Rost", "typeId": oil}))),
		e.remove(fmt.Sprintf("/api/catalog/%d", e.create("/catalog", j{"name": "Filter", "typeId": oil}))),
		e.remove(fmt.Sprintf("/api/shopping/%d", e.create("/shopping", j{"name": "Öl", "typeId": oil}))),
		e.remove(fmt.Sprintf("/api/visits/%d", visit)),
	}
	e.remove(fmt.Sprintf("/api/tires/%d", tire))
	e.exec(`DELETE FROM maintenance_types WHERE id = ?`, oil)
	for _, undo := range undos {
		expect(t, e.h, "POST", undo, j{}, e.a, 204)
	}
	for _, table := range []string{"todos", "catalog_parts", "shopping_items"} {
		if n := e.count(`SELECT COUNT(*) FROM ` + table + ` WHERE type_id IS NULL`); n != 1 {
			t.Errorf("%s: %d", table, n)
		}
	}
	if n := e.count(`SELECT COUNT(*) FROM visit_items WHERE tire_set_id IS NULL`); n != 1 {
		t.Errorf("Termin: %d", n)
	}
}

func TestUndoRequiredReferenceGone(t *testing.T) {
	e := newUndoEnv(t)
	oil := e.types["oil_change"]
	undo := e.remove(fmt.Sprintf("/api/visits/%d",
		e.create("/visits", j{"date": "2026-04-01", "items": []j{{"typeId": oil}}})))
	e.exec(`CREATE TEMP TABLE saved AS SELECT * FROM maintenance_types WHERE id = ?`, oil)
	e.exec(`DELETE FROM maintenance_types WHERE id = ?`, oil)
	expect(t, e.h, "POST", undo, j{}, e.a, 409)
	// Der Eintrag bleibt: mit der Art klappt es doch noch.
	e.exec(`INSERT INTO maintenance_types SELECT * FROM saved`)
	expect(t, e.h, "POST", undo, j{}, e.a, 204)
}

// Wird eine eigene Art innerhalb der Frist gelöscht, legt Rückgängig sie neu an.
func TestUndoRecreatesDeletedType(t *testing.T) {
	e := newUndoEnv(t)
	var typ struct{ ID int64 }
	json.Unmarshal([]byte(expect(t, e.h, "POST", "/api/maintenance/types", j{"label": "Politur", "intervalKm": 700}, e.a, 201)), &typ)
	visit := e.create("/visits", j{"date": "2026-04-01", "items": []j{{"typeId": typ.ID}}})
	todo := e.create("/todos", j{"title": "glänzen", "typeId": typ.ID})
	undos := []string{
		e.remove(fmt.Sprintf("/api/visits/%d", visit)),
		e.remove(fmt.Sprintf("/api/todos/%d", todo)),
	}
	expect(t, e.h, "DELETE", fmt.Sprintf("/api/maintenance/types/%d", typ.ID), nil, e.a, 204)
	for _, undo := range undos {
		expect(t, e.h, "POST", undo, j{}, e.a, 204)
	}
	const q = `SELECT COUNT(*) FROM %s r JOIN maintenance_types t ON t.id = r.type_id
		WHERE t.label = 'Politur' AND t.interval_km = 700 AND t.user_id IS NOT NULL`
	for _, table := range []string{"visit_items", "todos"} {
		if n := e.count(fmt.Sprintf(q, table)); n != 1 {
			t.Errorf("%s: %d", table, n)
		}
	}
	if n := e.count(`SELECT COUNT(*) FROM maintenance_types WHERE label LIKE 'Politur%'`); n != 1 {
		t.Errorf("Arten: %d", n)
	}
}

func TestUndoTireRelinkIgnoresReusedIDs(t *testing.T) {
	e := newUndoEnv(t)
	tire := e.create("/tires", j{"name": "Winter", "season": "winter"})
	item := j{"typeId": e.types["tire_change"], "tireSeason": "winter", "tireSetId": tire}
	old := e.create("/visits", j{"date": "2026-04-01", "items": []j{item}})
	undo := e.remove(fmt.Sprintf("/api/tires/%d", tire))
	e.remove(fmt.Sprintf("/api/visits/%d", old))
	delete(item, "tireSetId")
	item["typeId"] = e.types["oil_change"]
	delete(item, "tireSeason")
	e.create("/visits", j{"date": "2026-05-01", "items": []j{item}})
	expect(t, e.h, "POST", undo, j{}, e.a, 204)
	if n := e.count(`SELECT COUNT(*) FROM visit_items WHERE tire_set_id IS NOT NULL`); n != 0 {
		t.Errorf("fremder Termin verknüpft: %d", n)
	}
}

func TestReminderWriteFailures(t *testing.T) {
	k := newKomfort(t)
	k.setup(t)
	exec := func(q string) {
		if _, err := k.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// Kann der Versuch nicht vermerkt werden, geht nichts hinaus.
	exec(`CREATE TRIGGER broken BEFORE UPDATE ON discord_reminders BEGIN SELECT RAISE(ABORT, 'voll'); END`)
	if got := append(k.tick(t), k.tick(t)...); len(got) != 0 {
		t.Fatalf("ohne Vermerk: %v", got)
	}
	exec(`DROP TRIGGER broken`)
	expect(t, k.h, "POST", fmt.Sprintf("/api/cars/%d/todos", k.car), j{"title": "Rost", "until": k.day(1)}, k.a, 201)
	exec(`CREATE TRIGGER broken BEFORE INSERT ON discord_sent BEGIN SELECT RAISE(ABORT, 'voll'); END`)
	if got := k.tick(t); len(got) != 1 {
		t.Fatalf("erster Lauf: %v", got)
	}
	for range 3 {
		if got := k.tick(t); len(got) != 0 {
			t.Fatalf("Schleife: %v", got)
		}
		k.now = k.now.Add(2 * time.Hour)
	}
}

func TestReminderMovedDates(t *testing.T) {
	k := newKomfort(t)
	k.setup(t)
	k.tick(t)
	next := func() []string {
		t.Helper()
		k.now = k.now.AddDate(0, 0, 1)
		return k.tick(t)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := k.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	one := func(step, want string) {
		t.Helper()
		if got := next(); len(got) != 1 || !strings.Contains(got[0], want) {
			t.Fatalf("%s: %q", step, got)
		}
	}
	none := func(step string) {
		t.Helper()
		if got := next(); len(got) != 0 {
			t.Fatalf("%s: %q", step, got)
		}
	}
	// Termin verschoben: überfällig, dann nur noch bald fällig.
	k.oil(t, k.day(-400), k.day(-30))
	one("Öl", "überfällig")
	exec(`UPDATE visit_items SET due_date = ?`, k.day(8))
	one("verschoben", "bald fällig")
	none("unverändert")

	// Zurück auf denselben Tag, nachdem nichts mehr anstand.
	until := k.day(9)
	expect(t, k.h, "POST", fmt.Sprintf("/api/cars/%d/todos", k.car), j{"title": "Rost", "until": until}, k.a, 201)
	one("Vormerkung", "Rost")
	exec(`UPDATE todos SET until = ?`, k.day(300))
	none("weit weg")
	exec(`UPDATE todos SET until = ?`, until)
	one("wieder da", "Rost")

	// Profil korrigiert und später wieder abgefahren.
	expect(t, k.h, "POST", fmt.Sprintf("/api/cars/%d/tires", k.car),
		j{"name": "Winterräder", "season": "winter", "treadMm": 1.0, "treadDate": k.day(0)}, k.a, 201)
	one("Profil", "Winterräder")
	exec(`UPDATE tire_sets SET tread_mm = 7`)
	none("korrigiert")
	exec(`UPDATE tire_sets SET tread_mm = 1`)
	one("abgefahren", "Winterräder")
}

func TestReminderWebhookAndForbidden(t *testing.T) {
	k := newKomfort(t)
	k.setup(t)
	k.tick(t)
	// 403 schaltet nicht ab, sondern versucht es später wieder.
	expect(t, k.h, "POST", fmt.Sprintf("/api/cars/%d/todos", k.car), j{"title": "Rost", "until": k.day(1)}, k.a, 201)
	k.now = k.now.AddDate(0, 0, 1)
	k.d.answer(403)
	k.tick(t)
	k.d.answer(0)
	k.now = k.now.Add(2 * time.Hour)
	if got := k.tick(t); len(got) != 1 {
		t.Fatalf("nach 403: %v", got)
	}
	// Eine erneut eingetragene Adresse hebt die Abschaltung auf.
	if _, err := k.db.Exec(`UPDATE discord_reminders SET error = 'abgeschaltet'`); err != nil {
		t.Fatal(err)
	}
	k.setup(t)
	if got := expect(t, k.h, "GET", "/api/reminders", nil, k.a, 200); !strings.Contains(got, `"error":""`) {
		t.Errorf("Fehler bleibt: %s", got)
	}
	// Eine neue Adresse bekommt noch am selben Tag ihre Übersicht.
	expect(t, k.h, "PUT", "/api/reminders", j{"webhookUrl": hook + "x", "todos": true, "time": "08:00"}, k.a, 200)
	var day string
	k.db.QueryRow(`SELECT last_run_day FROM discord_reminders`).Scan(&day)
	if day != "" {
		t.Errorf("last_run_day: %q", day)
	}
}

func TestPasswordChangeRevokesCalendar(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	var v struct{ Token string }
	json.Unmarshal([]byte(expect(t, h, "POST", "/api/calendar", j{}, a, 201)), &v)
	path := "/kalender/" + v.Token + ".ics"
	expect(t, h, "GET", path, nil, nil, 200)
	expect(t, h, "PUT", "/api/account/password", j{"currentPassword": "geheim123", "newPassword": "ganz-neu-456"}, a, 200)
	expect(t, h, "GET", path, nil, nil, 404)
}
