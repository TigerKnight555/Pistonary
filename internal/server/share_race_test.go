package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
)

// foreignRefs zählt Verweise auf Arten von Benutzern ohne Zugriff.
func (e *shareEnv) foreignRefs(car int64) (n int) {
	e.t.Helper()
	err := e.db.QueryRow(`SELECT COUNT(*) FROM (
			SELECT i.type_id FROM visit_items i JOIN visits v ON v.id = i.visit_id WHERE v.car_id = ?1
			UNION ALL SELECT type_id FROM car_maintenance_settings WHERE car_id = ?1
			UNION ALL SELECT type_id FROM todos WHERE car_id = ?1
			UNION ALL SELECT type_id FROM catalog_parts WHERE car_id = ?1
			UNION ALL SELECT type_id FROM shopping_items WHERE car_id = ?1) r
		JOIN maintenance_types t ON t.id = r.type_id
		JOIN cars c ON c.id = ?1
		WHERE t.user_id <> c.owner_id AND t.user_id NOT IN (SELECT user_id FROM car_shares WHERE car_id = ?1)`, car).Scan(&n)
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

// Schreibzugriffe, die sich mit dem Ende der Freigabe überschneiden, dürfen
// keine fremden Arten am Fahrzeug hinterlassen.
func TestShareRevokeWhileWriting(t *testing.T) {
	e := newShareEnv(t)
	for round := range 8 {
		car := newCar(t, e.h, e.owner, nil)
		e.share(car, "member")
		base := fmt.Sprintf("/api/cars/%d", car)
		typ := e.create(e.member, "/api/maintenance/types", j{"label": fmt.Sprintf("Art %d", round)})
		visit := j{"date": "2026-01-02", "items": []j{{"typeId": typ}}}
		old := e.create(e.member, base+"/visits", j{"date": "2026-01-01", "items": []j{{"typeId": typ}}})
		todo := e.create(e.member, base+"/todos", j{"title": "x", "typeId": typ})
		part := e.create(e.member, base+"/catalog", j{"name": "Teil"})
		item := e.create(e.member, base+"/shopping", j{"name": "Öl"})

		type write struct {
			who    []*http.Cookie
			method string
			path   string
			body   any
		}
		var writes []write
		for _, who := range [][]*http.Cookie{e.member, e.owner} {
			writes = append(writes,
				write{who, "PUT", fmt.Sprintf("%s/maintenance/settings/%d", base, typ), j{"tracked": true}},
				write{who, "PUT", base + "/maintenance/tracked", j{"typeIds": []int64{typ}}},
				write{who, "POST", base + "/visits", visit},
				write{who, "PUT", fmt.Sprintf("/api/visits/%d", old), visit},
				write{who, "POST", base + "/todos", j{"title": "y", "typeId": typ}},
				write{who, "PUT", fmt.Sprintf("/api/todos/%d", todo), j{"title": "z", "typeId": typ}},
				write{who, "POST", base + "/catalog", j{"name": "Neu", "typeId": typ}},
				write{who, "PUT", fmt.Sprintf("/api/catalog/%d", part), j{"name": "Teil", "typeId": typ}},
				write{who, "POST", base + "/shopping", j{"name": "Neu", "typeId": typ}},
				write{who, "PUT", fmt.Sprintf("/api/shopping/%d", item), j{"name": "Öl", "typeId": typ}},
			)
		}
		var wg sync.WaitGroup
		start := make(chan struct{})
		run := func(w write) {
			defer wg.Done()
			<-start
			rec := httpxtest.Call(t, e.h, w.method, w.path, w.body, w.who)
			if rec.Code >= 500 {
				t.Errorf("%s %s: %d %s", w.method, w.path, rec.Code, rec.Body)
			}
		}
		for _, w := range writes {
			wg.Add(1)
			go run(w)
		}
		wg.Add(1)
		go run(write{e.owner, "DELETE", fmt.Sprintf("%s/shares/%d", base, e.ids["member"]), nil})
		close(start)
		wg.Wait()
		if n := e.foreignRefs(car); n != 0 {
			t.Fatalf("Runde %d: %d Verweise auf fremde Arten", round, n)
		}
	}
	expect(t, e.h, "DELETE", "/api/account", j{"password": "geheim123", "confirm": "LÖSCHEN"}, e.member, 204)
}

// Reste aus früheren Überschneidungen: Die Kontolöschung räumt sie mit auf,
// auch ohne Freigabe.
func TestShareLeftoversOnAccountDelete(t *testing.T) {
	e := newShareEnv(t)
	car := newCar(t, e.h, e.owner, nil)
	typ := e.create(e.member, "/api/maintenance/types", j{"label": "Politur"})
	for _, q := range []string{
		`INSERT INTO visits(id, car_id, date) VALUES(1, ?1, '2026-01-01')`,
		`INSERT INTO visit_items(visit_id, type_id) VALUES(1, ?2)`,
	} {
		if _, err := e.db.Exec(q, car, typ); err != nil {
			t.Fatal(err)
		}
	}
	expect(t, e.h, "DELETE", "/api/account", j{"password": "geheim123", "confirm": "LÖSCHEN"}, e.member, 204)
	if got := e.carTypes(e.owner, car)["Politur"]; !got.Own {
		t.Errorf("Art: %+v", got)
	}
}

type setting struct {
	owner  int64
	label  string
	custom bool
	km     *int64
	active bool
}

// settings sind die Einstellungen eines Fahrzeugs zu eigenen Wartungsarten.
func (e *shareEnv) settings(car int64) map[string]setting {
	e.t.Helper()
	rows, err := e.db.Query(`SELECT t.user_id, t.label, s.interval_custom, s.interval_km, s.active
		FROM car_maintenance_settings s JOIN maintenance_types t ON t.id = s.type_id
		WHERE s.car_id = ? AND t.user_id IS NOT NULL`, car)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]setting{}
	for rows.Next() {
		var s setting
		if err := rows.Scan(&s.owner, &s.label, &s.custom, &s.km, &s.active); err != nil {
			e.t.Fatal(err)
		}
		out[s.label] = s
	}
	return out
}

func TestShareKeepsOwnerSettings(t *testing.T) {
	for name, memberSetting := range map[string]j{
		"ohne Abweichung":   {"tracked": true},
		"eigenes Intervall": {"tracked": true, "intervalCustom": true, "intervalKm": 111},
		"abgeschaltet":      {"tracked": true, "active": false},
		"ungeklärt":         {"tracked": true, "unrecorded": "due"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newShareEnv(t)
			car := newCar(t, e.h, e.owner, nil)
			e.share(car, "member")
			base := fmt.Sprintf("/api/cars/%d/maintenance/settings/", car)
			mine := e.create(e.owner, "/api/maintenance/types", j{"label": "Politur"})
			theirs := e.create(e.member, "/api/maintenance/types", j{"label": "Politur"})
			expect(t, e.h, "PUT", fmt.Sprint(base, mine), j{"tracked": true, "intervalCustom": true, "intervalKm": 999}, e.owner, 200)
			expect(t, e.h, "PUT", fmt.Sprint(base, theirs), memberSetting, e.member, 200)
			expect(t, e.h, "DELETE", fmt.Sprintf("/api/cars/%d/shares/%d", car, e.ids["member"]), nil, e.owner, 204)

			got := e.settings(car)
			if s := got["Politur"]; s.km == nil || *s.km != 999 || !s.active {
				t.Errorf("Einstellung des Besitzers: %+v", s)
			}
			copied, ok := got["Politur (2)"]
			if wantCopy := name != "ohne Abweichung"; ok != wantCopy || len(got) != map[bool]int{false: 1, true: 2}[wantCopy] {
				t.Fatalf("Einstellungen: %+v", got)
			}
			if ok && (copied.owner != e.ids["owner"] || name == "abgeschaltet" && copied.active ||
				name == "eigenes Intervall" && (copied.km == nil || *copied.km != 111)) {
				t.Errorf("Kopie: %+v", copied)
			}
			if n := e.foreignRefs(car); n != 0 {
				t.Errorf("fremde Verweise: %d", n)
			}
		})
	}
}

// Erneutes Teilen und Entfernen legt keine weiteren Kopien an.
func TestShareReuseCopy(t *testing.T) {
	for name, memberSetting := range map[string]j{
		"ohne Abweichung":   {"tracked": true},
		"eigenes Intervall": {"tracked": true, "intervalCustom": true, "intervalKm": 111},
	} {
		t.Run(name, func(t *testing.T) {
			e := newShareEnv(t)
			car := newCar(t, e.h, e.owner, nil)
			theirs := e.create(e.member, "/api/maintenance/types", j{"label": "Politur"})
			for range 3 {
				e.share(car, "member")
				expect(t, e.h, "PUT", fmt.Sprintf("/api/cars/%d/maintenance/settings/%d", car, theirs), memberSetting, e.member, 200)
				expect(t, e.h, "DELETE", fmt.Sprintf("/api/cars/%d/shares/%d", car, e.ids["member"]), nil, e.owner, 204)
			}
			var list []typeInfo
			json.Unmarshal([]byte(e.get(e.owner, "/api/maintenance/types")), &list)
			custom := 0
			for _, x := range list {
				if x.Own {
					custom++
				}
			}
			if custom != 1 {
				t.Errorf("eigene Arten: %d %+v", custom, list)
			}
		})
	}
}

// Ungenutzte private Arten eines Mitbenutzers erscheinen nicht im Export.
func TestShareExportHidesUnusedTypes(t *testing.T) {
	e := newShareEnv(t)
	car := newCar(t, e.h, e.owner, nil)
	e.share(car, "member")
	base := fmt.Sprintf("/api/cars/%d/maintenance/", car)
	e.create(e.member, "/api/maintenance/types", j{"label": "Geheim eins"})
	second := e.create(e.member, "/api/maintenance/types", j{"label": "Geheim zwei"})
	expect(t, e.h, "PUT", base+"tracked", j{"typeIds": []int64{}}, e.member, 200)
	var n int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM car_maintenance_settings s JOIN maintenance_types t ON t.id = s.type_id
		WHERE t.user_id IS NOT NULL`).Scan(&n); err != nil || n != 0 {
		t.Errorf("Zeilen für nicht gewählte eigene Arten: %d %v", n, err)
	}
	expect(t, e.h, "PUT", fmt.Sprint(base, "settings/", second), j{"tracked": false}, e.member, 200)
	if got := e.get(e.owner, "/api/export"); strings.Contains(got, "Geheim") {
		t.Errorf("Export: %s", got)
	}
	expect(t, e.h, "DELETE", fmt.Sprintf("/api/cars/%d/shares/%d", car, e.ids["member"]), nil, e.owner, 204)
	if n := e.foreignRefs(car); n != 0 {
		t.Errorf("fremde Verweise nach dem Entfernen: %d", n)
	}
}

// IDs aus dem Rumpf, die zu einem anderen Fahrzeug gehören, werden abgewiesen.
func TestShareForeignBodyIDs(t *testing.T) {
	e := newShareEnv(t)
	car, other := newCar(t, e.h, e.owner, nil), newCar(t, e.h, e.stranger, nil)
	e.share(car, "member")
	base := fmt.Sprintf("/api/cars/%d", car)
	foreign := fmt.Sprintf("/api/cars/%d", other)
	tire := e.create(e.stranger, foreign+"/tires", j{"name": "Winter", "season": "winter"})
	todo := e.create(e.stranger, foreign+"/todos", j{"title": "fremd"})
	typ := e.create(e.stranger, "/api/maintenance/types", j{"label": "fremd"})
	types := maintTypes(t, e.h, e.owner)
	for _, who := range [][]*http.Cookie{e.member, e.owner} {
		visit := e.create(who, base+"/visits", j{"date": "2026-01-01", "items": []j{{"typeId": types["oil_change"]}}})
		bad := []j{
			{"date": "2026-01-02", "items": []j{{"typeId": types["tire_change"], "tireSetId": tire}}},
			{"date": "2026-01-02", "items": []j{{"typeId": typ}}},
		}
		for _, body := range bad {
			expect(t, e.h, "POST", base+"/visits", body, who, 400)
			expect(t, e.h, "PUT", fmt.Sprintf("/api/visits/%d", visit), body, who, 400)
		}
		expect(t, e.h, "POST", base+"/visits", j{"date": "2026-01-02", "todoId": todo,
			"items": []j{{"typeId": types["oil_change"]}}}, who, 404)
		for _, path := range []string{"/todos", "/catalog", "/shopping"} {
			body := j{"title": "x", "typeId": typ}
			if path != "/todos" {
				body = j{"name": "x", "typeId": typ}
			}
			expect(t, e.h, "POST", base+path, body, who, 400)
		}
		expect(t, e.h, "PUT", fmt.Sprintf("%s/maintenance/settings/%d", base, typ), j{"tracked": true}, who, 404)
		expect(t, e.h, "PUT", base+"/maintenance/tracked", j{"typeIds": []int64{typ}}, who, 404)
	}
	if got := e.get(e.stranger, foreign+"/todos"); !strings.Contains(got, "fremd") {
		t.Errorf("fremde Vormerkung: %s", got)
	}
}
