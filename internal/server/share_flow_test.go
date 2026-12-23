package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
)

func (e *shareEnv) get(who []*http.Cookie, path string) string {
	e.t.Helper()
	return expect(e.t, e.h, "GET", path, nil, who, 200)
}

func (e *shareEnv) invite(car int64, who []*http.Cookie, email string, status int) string {
	e.t.Helper()
	return expect(e.t, e.h, "POST", fmt.Sprintf("/api/cars/%d/shares", car), j{"email": email}, who, status)
}

func TestShareManage(t *testing.T) {
	e := newShareEnv(t)
	car := newCar(t, e.h, e.owner, nil)
	shares := fmt.Sprintf("/api/cars/%d/shares", car)

	if got := e.invite(car, e.owner, "niemand@example.org", 400); !strings.Contains(got, "kein Konto") {
		t.Errorf("unbekannt: %s", got)
	}
	e.invite(car, e.owner, "owner@example.org", 400)
	e.invite(car, e.owner, " MEMBER@example.org ", 201)
	if got := e.invite(car, e.owner, "member@example.org", 400); !strings.Contains(got, "schon geteilt") {
		t.Errorf("doppelt: %s", got)
	}
	e.invite(car, e.owner, "ex@example.org", 201)

	if got := e.get(e.owner, shares); !strings.Contains(got, "member@example.org") || !strings.Contains(got, "ex@example.org") {
		t.Errorf("Liste: %s", got)
	}
	own := e.get(e.owner, "/api/cars")
	if !strings.Contains(own, `"role":"owner"`) || !strings.Contains(own, `"sharedCount":2`) {
		t.Errorf("Besitzer: %s", own)
	}
	mine := e.get(e.member, "/api/cars")
	if !strings.Contains(mine, `"role":"member"`) || !strings.Contains(mine, `"ownerName":"Test"`) ||
		strings.Contains(mine, "sharedCount") || strings.Contains(mine, "@example.org") {
		t.Errorf("Mitbenutzer: %s", mine)
	}
	// Ein Mitbenutzer entfernt niemanden außer sich selbst.
	expect(t, e.h, "DELETE", fmt.Sprintf("%s/%d", shares, e.ids["ex"]), nil, e.member, 403)
	for who, want := range map[string]string{"owner": `{"people":2}`, "member": `{"people":0}`} {
		c := map[string][]*http.Cookie{"owner": e.owner, "member": e.member}[who]
		if got := strings.TrimSpace(e.get(c, "/api/account/sharing")); got != want {
			t.Errorf("%s: %s", who, got)
		}
	}
	expect(t, e.h, "DELETE", fmt.Sprintf("%s/%d", shares, e.ids["member"]), nil, e.member, 204)
	if got := strings.TrimSpace(e.get(e.member, "/api/cars")); got != "[]" {
		t.Errorf("nach dem Verlassen: %s", got)
	}

	// Höchstens 20.
	for i := range 19 {
		res, err := e.db.Exec(`INSERT INTO users(name, email, password_hash) VALUES('x', ?, 'x')`, fmt.Sprintf("x%d@example.org", i))
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		if _, err := e.db.Exec(`INSERT INTO car_shares(car_id, user_id) VALUES(?, ?)`, car, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.invite(car, e.owner, "member@example.org", 400); !strings.Contains(got, "höchstens 20") {
		t.Errorf("Grenze: %s", got)
	}
	// Bremse je Benutzer (bisher 6 Versuche); Fremde zählen nicht mit.
	for range 4 {
		e.invite(car, e.owner, "niemand@example.org", 400)
	}
	e.invite(car, e.owner, "niemand@example.org", 429)
	e.invite(car, e.stranger, "niemand@example.org", 404)
	other := newCar(t, e.h, e.member, nil)
	e.invite(other, e.member, "owner@example.org", 201)
}

func TestShareOverviews(t *testing.T) {
	e := newShareEnv(t)
	car := newCar(t, e.h, e.owner, j{"model": "Familienauto"})
	e.share(car, "member")
	base := fmt.Sprintf("/api/cars/%d", car)
	e.create(e.owner, base+"/todos", j{"title": "Scheibenwischer", "until": "2026-01-01"})

	var feed struct{ Token string }
	json.Unmarshal([]byte(expect(t, e.h, "POST", "/api/calendar", j{}, e.member, 201)), &feed)
	ics := func() string { return e.get(nil, "/kalender/"+feed.Token+".ics") }
	if !strings.Contains(ics(), "Scheibenwischer") {
		t.Error("Kalender ohne geteiltes Fahrzeug")
	}
	if got := e.get(e.member, "/api/export"); strings.Contains(got, "Familienauto") || strings.Contains(got, "Scheibenwischer") {
		t.Errorf("Export enthält Geteiltes: %s", got)
	}
	expect(t, e.h, "PATCH", "/api/settings", j{"selectedCarId": car}, e.member, 200)
	expect(t, e.h, "DELETE", fmt.Sprintf("%s/shares/%d", base, e.ids["member"]), nil, e.owner, 204)
	if strings.Contains(ics(), "Scheibenwischer") {
		t.Error("Kalender nach dem Entfernen")
	}

	// Besitzer weg: Fahrzeug auch für Mitbenutzer; Mitbenutzer weg: nur die Freigabe.
	e.share(car, "member", "ex")
	expect(t, e.h, "DELETE", "/api/account", j{"password": "geheim123", "confirm": "LÖSCHEN"}, e.ex, 204)
	e.get(e.owner, base)
	expect(t, e.h, "DELETE", "/api/account", j{"password": "geheim123", "confirm": "LÖSCHEN"}, e.owner, 204)
	expect(t, e.h, "GET", base, nil, e.member, 404)
}

func TestShareUndo(t *testing.T) {
	e := newShareEnv(t)
	car := newCar(t, e.h, e.owner, nil)
	e.share(car, "member")
	base := fmt.Sprintf("/api/cars/%d", car)
	drop := func() string {
		id := e.create(e.member, base+"/todos", j{"title": "x"})
		return "/api/undo/" + e.remove(e.member, fmt.Sprintf("/api/todos/%d", id))
	}
	first := drop()
	expect(t, e.h, "POST", first, j{}, e.owner, 409) // fremder Schlüssel
	expect(t, e.h, "POST", first, j{}, e.stranger, 409)
	expect(t, e.h, "POST", first, j{}, e.member, 204)
	second := drop()
	expect(t, e.h, "DELETE", fmt.Sprintf("%s/shares/%d", base, e.ids["member"]), nil, e.owner, 204)
	expect(t, e.h, "POST", second, j{}, e.member, 409)
}

type typeInfo struct {
	ID         int64  `json:"id"`
	Label      string `json:"label"`
	Own        bool   `json:"own"`
	IntervalKm *int64 `json:"intervalKm"`
}

func (e *shareEnv) carTypes(who []*http.Cookie, car int64) map[string]typeInfo {
	e.t.Helper()
	var list []typeInfo
	json.Unmarshal([]byte(e.get(who, fmt.Sprintf("/api/cars/%d/maintenance/types", car))), &list)
	out := map[string]typeInfo{}
	for _, t := range list {
		out[t.Label] = t
	}
	return out
}

func TestShareTypes(t *testing.T) {
	e := newShareEnv(t)
	car := newCar(t, e.h, e.owner, nil)
	e.share(car, "member")
	base := fmt.Sprintf("/api/cars/%d", car)
	newType := func(who []*http.Cookie, label string) int64 {
		return e.create(who, "/api/maintenance/types", j{"label": label, "intervalKm": 5000})
	}
	ownerUsed, ownerPrivate := newType(e.owner, "Klimaservice"), newType(e.owner, "Geheim Besitzer")
	memberUsed, memberTodo := newType(e.member, "Unterboden"), newType(e.member, "Politur")
	memberPrivate := newType(e.member, "Geheim Mitglied")
	visit := func(who []*http.Cookie, typeID int64, status int) {
		t.Helper()
		expect(t, e.h, "POST", base+"/visits", j{"date": "2026-01-02", "items": []j{{"typeId": typeID}}}, who, status)
	}
	// Ungenutzte private Arten bleiben unsichtbar und unbenutzbar.
	visit(e.member, ownerPrivate, 400)
	visit(e.owner, memberPrivate, 400)
	expect(t, e.h, "PUT", fmt.Sprintf("%s/maintenance/settings/%d", base, ownerPrivate), j{"tracked": true}, e.member, 404)

	expect(t, e.h, "PUT", fmt.Sprintf("%s/maintenance/settings/%d", base, ownerUsed), j{"tracked": true}, e.owner, 200)
	visit(e.member, ownerUsed, 201) // überwacht: auch der Mitbenutzer trägt ein
	visit(e.member, memberUsed, 201)
	e.create(e.member, base+"/todos", j{"title": "glänzen", "typeId": memberTodo})
	// Die ganze Auswahl speichern macht Unbenutztes nicht sichtbar.
	expect(t, e.h, "PUT", base+"/maintenance/tracked", j{"typeIds": []int64{ownerUsed, memberUsed}}, e.member, 200)

	for name, who := range map[string][]*http.Cookie{"Besitzer": e.owner, "Mitglied": e.member} {
		got := e.carTypes(who, car)
		for _, label := range []string{"Klimaservice", "Unterboden", "Politur"} {
			if got[label].ID == 0 || got[label].IntervalKm == nil {
				t.Errorf("%s sieht %s nicht", name, label)
			}
		}
		if overview := e.get(who, base+"/maintenance"); !strings.Contains(overview, "Klimaservice") || !strings.Contains(overview, "Unterboden") {
			t.Errorf("%s: Übersicht %s", name, overview)
		}
	}
	if _, ok := e.carTypes(e.owner, car)["Geheim Mitglied"]; ok {
		t.Error("Besitzer sieht private Art")
	}
	if _, ok := e.carTypes(e.member, car)["Geheim Besitzer"]; ok {
		t.Error("Mitglied sieht private Art")
	}
	// Die globale Liste bleibt bei den eigenen.
	if got := e.get(e.member, "/api/maintenance/types"); strings.Contains(got, "Klimaservice") {
		t.Errorf("globale Liste: %s", got)
	}
	// Ändern und Löschen nur durch den Ersteller; Verwendetes bleibt.
	path := fmt.Sprintf("/api/maintenance/types/%d", ownerUsed)
	expect(t, e.h, "PUT", path, j{"label": "x"}, e.member, 404)
	expect(t, e.h, "DELETE", path, nil, e.member, 404)
	expect(t, e.h, "DELETE", path, nil, e.owner, 409)
	expect(t, e.h, "DELETE", fmt.Sprintf("/api/maintenance/types/%d", memberTodo), nil, e.member, 409)

	// Nach dem Entfernen behält der Besitzer lesbare, eigene Arten.
	expect(t, e.h, "DELETE", fmt.Sprintf("%s/shares/%d", base, e.ids["member"]), nil, e.owner, 204)
	got := e.carTypes(e.owner, car)
	for _, label := range []string{"Klimaservice", "Unterboden", "Politur"} {
		if !got[label].Own || got[label].IntervalKm == nil {
			t.Errorf("nach dem Entfernen: %s = %+v", label, got[label])
		}
	}
	if got["Unterboden"].ID == memberUsed {
		t.Error("hängt noch an der Art des Ex-Mitglieds")
	}
	expect(t, e.h, "PUT", fmt.Sprintf("/api/maintenance/types/%d", memberUsed), j{"label": "umbenannt"}, e.member, 200)
	expect(t, e.h, "DELETE", fmt.Sprintf("/api/maintenance/types/%d", memberTodo), nil, e.member, 204)
	if todos := e.get(e.owner, base+"/todos"); !strings.Contains(todos, `"typeLabel":"Politur"`) {
		t.Errorf("Vormerkung: %s", todos)
	}
	if overview := e.get(e.owner, base+"/maintenance"); !strings.Contains(overview, `"label":"Unterboden"`) ||
		strings.Contains(overview, "umbenannt") {
		t.Errorf("Einträge: %s", overview)
	}
}

func TestShareDeleteMemberAccount(t *testing.T) {
	e := newShareEnv(t)
	car, second := newCar(t, e.h, e.owner, nil), newCar(t, e.h, e.owner, nil)
	e.share(car, "member")
	e.share(second, "member")
	mine := e.create(e.owner, "/api/maintenance/types", j{"label": "Politur"})
	theirs := e.create(e.member, "/api/maintenance/types", j{"label": "Politur", "intervalKm": 100})
	for _, id := range []int64{car, second} {
		// Beide gleich benannten Arten in einem Termin: nichts wird zusammengelegt.
		base := fmt.Sprintf("/api/cars/%d", id)
		expect(t, e.h, "PUT", fmt.Sprintf("%s/maintenance/settings/%d", base, mine), j{"tracked": true}, e.owner, 200)
		e.create(e.member, base+"/visits", j{"date": "2026-01-02", "items": []j{{"typeId": mine}, {"typeId": theirs}}})
	}
	rec := httpxtest.Call(t, e.h, "DELETE", "/api/account", j{"password": "geheim123", "confirm": "LÖSCHEN"}, e.member)
	if rec.Code != 204 {
		t.Fatalf("Konto löschen: %d %s", rec.Code, rec.Body)
	}
	got := e.carTypes(e.owner, second)
	if got["Politur"].ID != mine || !got["Politur (2)"].Own {
		t.Errorf("Arten: %+v", got)
	}
	var n int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM maintenance_types WHERE user_id IS NOT NULL`).Scan(&n); err != nil || n != 2 {
		t.Errorf("Arten in der Datenbank: %d %v", n, err)
	}
}
