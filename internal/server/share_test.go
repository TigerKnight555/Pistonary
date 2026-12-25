package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/backup"
	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/selfupdate"
	"github.com/TigerKnight555/Pistonary/internal/storage"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

type shareEnv struct {
	t                           *testing.T
	h                           http.Handler
	db                          *storage.DB
	routes                      []string
	owner, member, ex, stranger []*http.Cookie
	ids                         map[string]int64 // Benutzer-IDs
}

func newShareEnv(t *testing.T) *shareEnv {
	e := &shareEnv{t: t, db: storagetest.Open(t), ids: map[string]int64{}}
	// Mit Sicherung, Selbst-Update und Oberfläche, damit alle Routen erscheinen.
	dir := t.TempDir()
	e.h = New(Deps{DB: e.db, Config: config.Config{AllowSignup: true, DataDir: dir},
		Backup:   backup.New(t.Context(), e.db.DB, dir, "", "v2.8.0"),
		Updater:  &selfupdate.Updater{Backup: func(string) error { return nil }, Now: time.Now},
		Frontend: fstest.MapFS{"index.html": {Data: []byte("x")}},
		OnRoute:  func(p string) { e.routes = append(e.routes, p) }})
	for name, who := range map[string]*[]*http.Cookie{"owner": &e.owner, "member": &e.member, "ex": &e.ex, "stranger": &e.stranger} {
		*who = register(t, e.h, name+"@example.org")
		e.ids[name] = userID(t, e.h, *who)
	}
	// Die Reihenfolge oben ist zufällig; kein Beteiligter soll der letzte Admin sein.
	if _, err := e.db.Exec(`UPDATE users SET is_admin = (id = ?)`, e.ids["stranger"]); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *shareEnv) create(who []*http.Cookie, path string, body j) int64 {
	e.t.Helper()
	var out struct{ ID int64 }
	json.Unmarshal([]byte(expect(e.t, e.h, "POST", path, body, who, 201)), &out)
	return out.ID
}

func (e *shareEnv) upload(who []*http.Cookie, method, path string) (int, string) {
	body := testJPEG(e.t)
	if method == "POST" {
		rec := post(e.h, path, "image/jpeg", body, who)
		return rec.Code, rec.Body.String()
	}
	rec := upload(e.h, path, "image/jpeg", bytes.NewReader(body), who)
	return rec.Code, rec.Body.String()
}

func testJPEG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 40, 30)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// share trägt die Freigabe direkt ein (an der Anfragebremse vorbei).
func (e *shareEnv) share(car int64, names ...string) {
	e.t.Helper()
	for _, n := range names {
		if _, err := e.db.Exec(`INSERT INTO car_shares(car_id, user_id) VALUES(?, ?)`, car, e.ids[n]); err != nil {
			e.t.Fatal(err)
		}
	}
}

// fixture ist ein geteiltes Fahrzeug mit je einem Eintrag jeder Art.
type fixture struct {
	id     map[string]int64
	exUndo string // Rückgängig-Schlüssel des Ex-Mitglieds, vor dem Entfernen geholt
}

func (e *shareEnv) remove(who []*http.Cookie, path string) string {
	e.t.Helper()
	rec := httpxtest.Call(e.t, e.h, "DELETE", path, nil, who)
	if rec.Code != 204 {
		e.t.Fatalf("DELETE %s: %d %s", path, rec.Code, rec.Body)
	}
	return rec.Header().Get("X-Undo-Token")
}

func (e *shareEnv) fixture() fixture {
	t := e.t
	t.Helper()
	o := e.owner
	f := fixture{id: map[string]int64{}}
	car := newCar(t, e.h, o, j{})
	f.id["car"] = car
	e.share(car, "member", "ex")
	base := fmt.Sprintf("/api/cars/%d", car)
	types := maintTypes(t, e.h, o)
	f.id["type"] = types["oil_change"]
	f.id["refuelings"] = e.create(o, base+"/refuelings", j{"date": "2026-01-01", "liters": 40, "priceCents": 6000, "mileageKm": 1000})
	visit := j{"date": "2026-01-02", "items": []j{{"typeId": types["oil_change"]}}}
	f.id["visits"] = e.create(o, base+"/visits", visit)
	for name, path := range map[string]string{"photo": fmt.Sprintf("/api/visits/%d/attachments", f.id["visits"]), "plate": base + "/plates"} {
		code, body := e.upload(o, "POST", path)
		var a struct{ ID int64 }
		if code != 201 || json.Unmarshal([]byte(body), &a) != nil {
			t.Fatalf("%s: %d %s", name, code, body)
		}
		f.id[name] = a.ID
	}
	if code, body := e.upload(o, "PUT", base+"/image"); code != 200 {
		t.Fatalf("Bild: %d %s", code, body)
	}
	f.id["todos"] = e.create(o, base+"/todos", j{"title": "Bremsen"})
	f.id["events"] = e.create(o, base+"/events", j{"title": "Unfall", "type": "other", "date": "2026-01-03"})
	f.id["expenses"] = e.create(o, base+"/expenses", j{"date": "2026-01-03", "description": "Parken", "amountCents": 100})
	f.id["shopping"] = e.create(o, base+"/shopping", j{"name": "Öl", "done": true})
	f.id["tires"] = e.create(o, base+"/tires", j{"name": "Winter", "season": "winter"})
	f.id["equipment"] = e.create(o, base+"/equipment", j{"name": "ABS"})
	f.id["valuations"] = e.create(o, base+"/valuations", j{"date": "2026-01-01", "valueCents": 100})
	f.id["catalog"] = e.create(o, base+"/catalog", j{"name": "Filter"})
	gone := e.create(e.ex, base+"/todos", j{"title": "weg"})
	f.exUndo = e.remove(e.ex, fmt.Sprintf("/api/todos/%d", gone))
	expect(t, e.h, "DELETE", fmt.Sprintf("%s/shares/%d", base, e.ids["ex"]), nil, o, 204)
	return f
}

type access struct {
	body   func(f fixture) any
	upload bool
	// Erwartete Antwort für Besitzer und Mitbenutzer; Fremde und Ex-Mitglieder
	// bekommen immer 404.
	owner, member int
}

func entry(status int, body any) access {
	return access{owner: status, member: status, body: func(fixture) any { return body }}
}

func ownerOnly(status int, body any) access {
	a := entry(status, body)
	a.member = 403
	return a
}

// accessTable nennt jede Route mit Fahrzeugbezug. Platzhalter: {car}, {todos}
// usw. sind IDs der Vorlage.
func (e *shareEnv) accessTable() map[string]map[string]access {
	table := map[string]map[string]access{}
	add := func(pattern string, a access, path ...string) {
		p := pattern[strings.Index(pattern, " ")+1:]
		if len(path) > 0 {
			p = path[0]
		}
		if table[pattern] == nil {
			table[pattern] = map[string]access{}
		}
		table[pattern][p] = a
	}
	car := j{"manufacturer": "VW", "model": "Golf"}
	add("GET /api/cars/{id}", entry(200, nil), "/api/cars/{car}")
	add("PUT /api/cars/{id}", ownerOnly(200, car), "/api/cars/{car}")
	add("DELETE /api/cars/{id}", ownerOnly(204, nil), "/api/cars/{car}")
	add("POST /api/cars/{id}/vin/lookup", ownerOnly(400, j{}), "/api/cars/{car}/vin/lookup")
	add("GET /api/cars/{id}/image", entry(200, nil), "/api/cars/{car}/image")
	img := ownerOnly(200, nil)
	img.upload = true
	add("PUT /api/cars/{id}/image", img, "/api/cars/{car}/image")
	add("DELETE /api/cars/{id}/image", ownerOnly(204, nil), "/api/cars/{car}/image")
	plate := ownerOnly(201, nil)
	plate.upload = true
	add("POST /api/cars/{id}/plates", plate, "/api/cars/{car}/plates")
	add("GET /api/cars/{id}/plates", entry(200, nil), "/api/cars/{car}/plates")
	photo := entry(201, nil)
	photo.upload = true
	add("POST /api/visits/{id}/attachments", photo, "/api/visits/{visits}/attachments")
	add("GET /api/attachments/{id}", entry(200, nil), "/api/attachments/{photo}")
	add("GET /api/attachments/{id}", entry(200, nil), "/api/attachments/{plate}")
	add("DELETE /api/attachments/{id}", entry(204, nil), "/api/attachments/{photo}")
	add("DELETE /api/attachments/{id}", ownerOnly(204, nil), "/api/attachments/{plate}")

	add("GET /api/cars/{id}/shares", ownerOnly(200, nil), "/api/cars/{car}/shares")
	add("POST /api/cars/{id}/shares", ownerOnly(201, j{"email": "stranger@example.org"}), "/api/cars/{car}/shares")
	// Verlassen darf das Mitglied, andere entfernen nur der Besitzer.
	leave := entry(204, nil)
	add("DELETE /api/cars/{id}/shares/{userId}", leave, fmt.Sprintf("/api/cars/{car}/shares/%d", e.ids["member"]))
	other := ownerOnly(404, nil) // das Ex-Mitglied ist nicht mehr eingetragen
	add("DELETE /api/cars/{id}/shares/{userId}", other, fmt.Sprintf("/api/cars/{car}/shares/%d", e.ids["ex"]))

	visit := func(f fixture) any {
		return j{"date": "2026-02-01", "items": []j{{"typeId": f.id["type"]}}}
	}
	add("GET /api/cars/{id}/maintenance", entry(200, nil), "/api/cars/{car}/maintenance")
	add("GET /api/cars/{id}/maintenance/types", entry(200, nil), "/api/cars/{car}/maintenance/types")
	add("PUT /api/cars/{id}/maintenance/settings/{typeId}", entry(200, j{"tracked": true}), "/api/cars/{car}/maintenance/settings/{type}")
	add("PUT /api/cars/{id}/maintenance/tracked", entry(200, j{"typeIds": []int64{}}), "/api/cars/{car}/maintenance/tracked")
	add("POST /api/cars/{id}/visits", access{owner: 201, member: 201, body: visit}, "/api/cars/{car}/visits")
	add("GET /api/visits/{id}", entry(200, nil), "/api/visits/{visits}")
	add("PUT /api/visits/{id}", access{owner: 200, member: 200, body: visit}, "/api/visits/{visits}")
	add("DELETE /api/visits/{id}", entry(204, nil), "/api/visits/{visits}")

	ref := j{"date": "2026-02-01", "liters": 30, "priceCents": 5000, "mileageKm": 1500}
	add("GET /api/cars/{id}/refuelings", entry(200, nil), "/api/cars/{car}/refuelings")
	add("POST /api/cars/{id}/refuelings", entry(201, ref), "/api/cars/{car}/refuelings")
	add("POST /api/cars/{id}/refuelings/batch", entry(201, j{"items": []j{ref}}), "/api/cars/{car}/refuelings/batch")
	add("GET /api/cars/{id}/refuelings.csv", entry(200, nil), "/api/cars/{car}/refuelings.csv")
	add("GET /api/cars/{id}/fuel/stats", entry(200, nil), "/api/cars/{car}/fuel/stats")
	add("PUT /api/refuelings/{id}", entry(200, ref), "/api/refuelings/{refuelings}")
	add("DELETE /api/refuelings/{id}", entry(204, nil), "/api/refuelings/{refuelings}")

	add("GET /api/cars/{id}/costs", entry(200, nil), "/api/cars/{car}/costs")
	add("GET /api/cars/{id}/costs/years", entry(200, nil), "/api/cars/{car}/costs/years")
	add("GET /api/cars/{id}/costs/since-purchase", entry(200, nil), "/api/cars/{car}/costs/since-purchase")

	crud := func(name string, list bool, body j) {
		if list {
			add("GET /api/cars/{id}/"+name, entry(200, nil), "/api/cars/{car}/"+name)
		}
		add("POST /api/cars/{id}/"+name, entry(201, body), "/api/cars/{car}/"+name)
		add("PUT /api/"+name+"/{id}", entry(200, body), "/api/"+name+"/{"+name+"}")
		add("DELETE /api/"+name+"/{id}", entry(204, nil), "/api/"+name+"/{"+name+"}")
	}
	crud("todos", true, j{"title": "Neu"})
	crud("events", true, j{"title": "Neu", "type": "other", "date": "2026-02-01"})
	crud("expenses", true, j{"date": "2026-02-01", "description": "Neu", "amountCents": 5})
	crud("shopping", true, j{"name": "Neu"})
	crud("tires", true, j{"name": "Neu", "season": "summer"})
	crud("equipment", true, j{"name": "Neu"})
	crud("valuations", true, j{"date": "2026-02-01", "valueCents": 5})
	crud("catalog", true, j{"name": "Neu"})
	add("DELETE /api/cars/{id}/shopping/done", entry(204, nil), "/api/cars/{car}/shopping/done")
	add("PATCH /api/settings", access{owner: 200, member: 200, body: func(f fixture) any { return j{"selectedCarId": f.id["car"]} }})
	return table
}

// Routen ohne Bezug zu einem einzelnen Fahrzeug. POST /api/undo prüft
// TestShareUndo, GET /api/cars und die Sammelstellen TestShareOverviews.
var otherRoutes = []string{
	"GET /healthz", "GET /api/system/instance", "/api/", "POST /api/undo/{token}",
	"GET /api/system/mail", "PUT /api/system/mail", "DELETE /api/system/mail", "POST /api/system/mail/test",
	"POST /api/auth/forgot", "POST /api/auth/reset",
	"GET /api/auth/config", "POST /api/auth/register", "POST /api/auth/login", "POST /api/auth/logout", "GET /api/auth/me",
	"PATCH /api/account", "PUT /api/account/password", "POST /api/account/logout-others", "DELETE /api/account",
	"GET /api/account/sharing",
	"GET /api/system/users", "POST /api/system/users", "PATCH /api/system/users/{id}",
	"PUT /api/system/users/{id}/password", "DELETE /api/system/users/{id}", "PUT /api/system/registration",
	"GET /api/system/version", "POST /api/system/update", "GET /api/system/update", "POST /api/system/update/check", "/",
	"GET /api/system/backup", "PUT /api/system/backup/settings", "POST /api/system/backup/run",
	"GET /api/system/backup/files/{name}", "DELETE /api/system/backup/files/{name}",
	"POST /api/system/backup/restore/upload", "POST /api/system/backup/restore/check",
	"POST /api/system/backup/restore/confirm", "POST /api/system/backup/restore/cancel",
	"GET /api/cars", "GET /api/cars/options", "POST /api/cars",
	"GET /api/maintenance/types", "POST /api/maintenance/types", "PUT /api/maintenance/types/{id}",
	"DELETE /api/maintenance/types/{id}",
	"GET /api/export", "GET /api/reminders", "PUT /api/reminders", "DELETE /api/reminders", "POST /api/reminders/test",
	"GET /api/reminders/preview", "GET /api/calendar", "POST /api/calendar", "DELETE /api/calendar", "GET /kalender/{file}",
}

func (e *shareEnv) call(who []*http.Cookie, method, path string, a access, f fixture) (int, string) {
	for k, id := range f.id {
		path = strings.ReplaceAll(path, "{"+k+"}", fmt.Sprint(id))
	}
	if a.upload {
		return e.upload(who, method, path)
	}
	var body any
	if a.body != nil {
		body = a.body(f)
	}
	rec := httpxtest.Call(e.t, e.h, method, path, body, who)
	return rec.Code, rec.Body.String()
}

func TestShareAccessTable(t *testing.T) {
	e := newShareEnv(t)
	table := e.accessTable()
	for _, r := range e.routes {
		if table[r] == nil && !slices.Contains(otherRoutes, r) {
			t.Errorf("Route %q fehlt in der Zugriffstabelle", r)
		}
	}
	for pattern, cases := range table {
		if !slices.Contains(e.routes, pattern) {
			t.Errorf("Route %q gibt es nicht", pattern)
			continue
		}
		method, _, _ := strings.Cut(pattern, " ")
		for path, a := range cases {
			f := e.fixture()
			// Die Abgewiesenen zuerst: sie dürfen nichts verändern.
			for _, c := range []struct {
				name string
				who  []*http.Cookie
				want int
			}{{"stranger", e.stranger, 404}, {"ex", e.ex, 404}, {"member", e.member, a.member}, {"owner", e.owner, a.owner}} {
				if c.name == "owner" {
					f = e.fixture() // der Mitbenutzer hat vielleicht gelöscht
				}
				if got, body := e.call(c.who, method, path, a, f); got != c.want {
					t.Errorf("%s %s als %s: %d statt %d %s", method, path, c.name, got, c.want, body)
				}
			}
		}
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
