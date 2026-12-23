package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

type j = map[string]any

func expect(t *testing.T, h http.Handler, method, path string, body any, who []*http.Cookie, status int) string {
	t.Helper()
	rec := httpxtest.Call(t, h, method, path, body, who)
	if rec.Code != status {
		t.Fatalf("%s %s: %d statt %d: %s", method, path, rec.Code, status, rec.Body)
	}
	return rec.Body.String()
}

func login(t *testing.T, h http.Handler, email, password string, status int) []*http.Cookie {
	t.Helper()
	rec := httpxtest.Call(t, h, "POST", "/api/auth/login", j{"email": email, "password": password}, nil)
	if rec.Code != status {
		t.Fatalf("login %s: %d %s", email, rec.Code, rec.Body)
	}
	return rec.Result().Cookies()
}

func userID(t *testing.T, h http.Handler, who []*http.Cookie) int64 {
	t.Helper()
	var u struct{ ID int64 }
	json.Unmarshal([]byte(expect(t, h, "GET", "/api/auth/me", nil, who, 200)), &u)
	return u.ID
}

func newCar(t *testing.T, h http.Handler, who []*http.Cookie, extra j) int64 {
	t.Helper()
	body := j{"manufacturer": "Toyota", "model": "Celica"}
	for k, v := range extra {
		body[k] = v
	}
	var c struct{ ID int64 }
	json.Unmarshal([]byte(expect(t, h, "POST", "/api/cars", body, who, 201)), &c)
	return c.ID
}

func TestSettings(t *testing.T) {
	h := newServer(t)
	a, b := register(t, h, "a@example.org"), register(t, h, "b@example.org")
	own, foreign := newCar(t, h, a, nil), newCar(t, h, b, nil)

	expect(t, h, "PATCH", "/api/settings", j{"theme": "dark"}, nil, 401)
	expect(t, h, "PATCH", "/api/settings", j{"selectedCarId": foreign}, a, 404)
	expect(t, h, "PATCH", "/api/settings", j{"theme": "pink"}, a, 400)
	expect(t, h, "PATCH", "/api/settings", j{"theme": "dark", "selectedCarId": own}, a, 200)
	expect(t, h, "PATCH", "/api/settings", j{"soonDays": 5}, a, 200)
	me := expect(t, h, "GET", "/api/auth/me", nil, a, 200)
	for _, want := range []string{`"theme":"dark"`, `"soonDays":5`, `"soonKm":1000`, fmt.Sprintf(`"selectedCarId":%d`, own)} {
		if !strings.Contains(me, want) {
			t.Errorf("me ohne %s: %s", want, me)
		}
	}
	if other := expect(t, h, "GET", "/api/auth/me", nil, b, 200); !strings.Contains(other, `"theme":"system"`) {
		t.Errorf("fremde Einstellungen geändert: %s", other)
	}
	export := expect(t, h, "GET", "/api/export", nil, a, 200)
	if !strings.Contains(export, `"theme":"dark"`) || strings.Contains(export, "password") {
		t.Errorf("export: %s", export)
	}
	expect(t, h, "DELETE", fmt.Sprintf("/api/cars/%d", own), nil, a, 204)
	if me := expect(t, h, "GET", "/api/auth/me", nil, a, 200); !strings.Contains(me, `"selectedCarId":null`) {
		t.Errorf("gelöschtes Fahrzeug bleibt gewählt: %s", me)
	}
}

func TestSoonThresholds(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	// Alle Arten ab sofort mit Kauf in der Vergangenheit: Status hängt an den Schwellen.
	car := newCar(t, h, a, j{"unrecordedDefault": "purchase", "purchaseDate": "2000-01-01", "mileageKm": 0})
	path := fmt.Sprintf("/api/cars/%d/maintenance", car)
	var types struct {
		Types []struct {
			Type struct {
				ID  int64
				Key string
			}
		}
	}
	json.Unmarshal([]byte(expect(t, h, "GET", path, nil, a, 200)), &types)
	var oil int64
	for _, ty := range types.Types {
		if ty.Type.Key == "oil_change" {
			oil = ty.Type.ID
		}
	}
	// Nur ein km-Intervall: 1500 km Rest bei Stand 0.
	expect(t, h, "PUT", fmt.Sprintf("%s/settings/%d", path, oil),
		j{"tracked": true, "active": true, "intervalCustom": true, "intervalKm": 1500, "intervalMonths": nil}, a, 200)
	status := func() string {
		var o struct {
			Types []struct {
				Type   struct{ Key string }
				Status string
			}
		}
		json.Unmarshal([]byte(expect(t, h, "GET", path, nil, a, 200)), &o)
		for _, ty := range o.Types {
			if ty.Type.Key == "oil_change" {
				return ty.Status
			}
		}
		return ""
	}
	if got := status(); got != "ok" {
		t.Fatalf("Standardschwelle: %s", got)
	}
	expect(t, h, "PATCH", "/api/settings", j{"soonKm": 2000}, a, 200)
	if got := status(); got != "soon" {
		t.Fatalf("eigene Schwelle: %s", got)
	}
}

func TestAccountChanges(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	register(t, h, "b@example.org")
	second := login(t, h, "a@example.org", "geheim123", 200)

	expect(t, h, "PATCH", "/api/account", j{"name": "Neu"}, a, 200)
	expect(t, h, "PATCH", "/api/account", j{"email": "c@example.org"}, a, 400)
	expect(t, h, "PATCH", "/api/account", j{"email": "b@example.org", "currentPassword": "geheim123"}, a, 409)
	expect(t, h, "PATCH", "/api/account", j{"email": "c@example.org", "currentPassword": "geheim123"}, a, 200)

	expect(t, h, "PUT", "/api/account/password", j{"currentPassword": "falsch123", "newPassword": "neuneuneu"}, a, 400)
	expect(t, h, "PUT", "/api/account/password", j{"currentPassword": "geheim123", "newPassword": "kurz"}, a, 400)
	expect(t, h, "PUT", "/api/account/password", j{"currentPassword": "geheim123", "newPassword": "neuneuneu"}, a, 200)
	expect(t, h, "GET", "/api/auth/me", nil, a, 200)
	expect(t, h, "GET", "/api/auth/me", nil, second, 401)

	third := login(t, h, "c@example.org", "neuneuneu", 200)
	expect(t, h, "POST", "/api/account/logout-others", j{}, a, 204)
	expect(t, h, "GET", "/api/auth/me", nil, third, 401)
	expect(t, h, "GET", "/api/auth/me", nil, a, 200)
}

func TestPasswordRateLimit(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	for range 10 {
		login(t, h, "a@example.org", "falsch123", 401)
	}
	login(t, h, "a@example.org", "geheim123", 429)
	wrong := j{"currentPassword": "falsch123", "newPassword": "neuneuneu"}
	for range 10 {
		expect(t, h, "PUT", "/api/account/password", wrong, a, 400)
	}
	expect(t, h, "PUT", "/api/account/password", wrong, a, 429)
}

func TestAdminPermissions(t *testing.T) {
	h := newServer(t)
	admin, user := register(t, h, "admin@example.org"), register(t, h, "user@example.org")
	id := userID(t, h, admin)
	path := fmt.Sprintf("/api/system/users/%d", id)
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/system/users"}, {"POST", "/api/system/users"}, {"PATCH", path},
		{"PUT", path + "/password"}, {"DELETE", path}, {"PUT", "/api/system/registration"},
	} {
		expect(t, h, c.method, c.path, j{}, user, 403)
		expect(t, h, c.method, c.path, j{}, nil, 401)
	}
	// Der letzte Admin bleibt.
	expect(t, h, "PATCH", path, j{"isAdmin": false}, admin, 409)
	expect(t, h, "DELETE", "/api/account", j{"password": "geheim123", "confirm": "LÖSCHEN"}, admin, 409)
	expect(t, h, "DELETE", path, j{"confirm": "admin@example.org"}, admin, 400) // eigenes Konto
	expect(t, h, "PUT", path+"/password", j{"password": "neuneuneu"}, admin, 400)

	// Rechte gelten ab der nächsten Anfrage.
	other := userID(t, h, user)
	expect(t, h, "PATCH", fmt.Sprintf("/api/system/users/%d", other), j{"isAdmin": true}, admin, 204)
	expect(t, h, "GET", "/api/system/users", nil, user, 200)
	list := expect(t, h, "GET", "/api/system/users", nil, admin, 200)
	if strings.Contains(list, "hash") || strings.Contains(list, "$2") {
		t.Fatalf("Hash in der Liste: %s", list)
	}
	expect(t, h, "PATCH", path, j{"isAdmin": false}, admin, 204)
	expect(t, h, "GET", "/api/system/users", nil, admin, 403)
}

func TestLastAdminRace(t *testing.T) {
	h := newServer(t)
	a, b := register(t, h, "a@example.org"), register(t, h, "b@example.org")
	ida, idb := userID(t, h, a), userID(t, h, b)
	expect(t, h, "PATCH", fmt.Sprintf("/api/system/users/%d", idb), j{"isAdmin": true}, a, 204)
	var wg sync.WaitGroup
	for _, c := range []struct {
		who []*http.Cookie
		id  int64
	}{{a, idb}, {b, ida}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			httpxtest.Call(t, h, "PATCH", fmt.Sprintf("/api/system/users/%d", c.id), j{"isAdmin": false}, c.who)
		}()
	}
	wg.Wait()
	admins := 0
	for _, who := range [][]*http.Cookie{a, b} {
		if strings.Contains(expect(t, h, "GET", "/api/auth/me", nil, who, 200), `"isAdmin":true`) {
			admins++
		}
	}
	if admins != 1 {
		t.Fatalf("Admins: %d", admins)
	}
}

func TestForcedPasswordChange(t *testing.T) {
	h := newServer(t)
	admin, user := register(t, h, "admin@example.org"), register(t, h, "user@example.org")
	id := userID(t, h, user)
	expect(t, h, "PUT", fmt.Sprintf("/api/system/users/%d/password", id), j{"password": "vorlaeufig"}, admin, 204)
	expect(t, h, "GET", "/api/auth/me", nil, user, 401)
	login(t, h, "user@example.org", "geheim123", 401)
	temp := login(t, h, "user@example.org", "vorlaeufig", 200)
	if me := expect(t, h, "GET", "/api/auth/me", nil, temp, 200); !strings.Contains(me, `"mustChangePassword":true`) {
		t.Fatalf("me: %s", me)
	}
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/cars"}, {"POST", "/api/cars"}, {"GET", "/api/export"}, {"PATCH", "/api/settings"},
		{"PATCH", "/api/account"}, {"DELETE", "/api/account"}, {"POST", "/api/account/logout-others"},
		{"GET", "/api/system/version"},
	} {
		if body := expect(t, h, c.method, c.path, j{}, temp, 403); !strings.Contains(body, "mustChangePassword") {
			t.Fatalf("%s: %s", c.path, body)
		}
	}
	expect(t, h, "PUT", "/api/account/password", j{"currentPassword": "vorlaeufig", "newPassword": "vorlaeufig"}, temp, 400)
	expect(t, h, "PUT", "/api/account/password", j{"currentPassword": "vorlaeufig", "newPassword": "dauerhaft"}, temp, 200)
	expect(t, h, "GET", "/api/cars", nil, temp, 200)
}

func TestDeleteUsersRemovesCarsAndFiles(t *testing.T) {
	db, dir := storagetest.Open(t), t.TempDir()
	h := New(Deps{DB: db, Config: config.Config{AllowSignup: true, DataDir: dir}})
	admin, user, self := register(t, h, "admin@example.org"), register(t, h, "user@example.org"), register(t, h, "self@example.org")
	uid := userID(t, h, user)
	var files []string
	for i, who := range [][]*http.Cookie{user, self} {
		car := newCar(t, h, who, nil)
		name := fmt.Sprintf("%032d.jpg", i)
		path := filepath.Join(dir, "uploads", name)
		os.MkdirAll(filepath.Dir(path), 0o700)
		os.WriteFile(path, []byte("x"), 0o600)
		if _, err := db.Exec(`INSERT INTO attachments(car_id, kind, file_name, content_type, size_bytes)
			VALUES(?, 'car_image', ?, 'image/jpeg', 1)`, car, name); err != nil {
			t.Fatal(err)
		}
		files = append(files, path)
	}
	path := fmt.Sprintf("/api/system/users/%d", uid)
	expect(t, h, "DELETE", path, j{"confirm": "falsch@example.org"}, admin, 400)
	expect(t, h, "DELETE", path, j{"confirm": "User@example.org"}, admin, 204)
	expect(t, h, "DELETE", path, j{"confirm": "user@example.org"}, admin, 404)
	expect(t, h, "DELETE", "/api/account", j{"password": "geheim123", "confirm": "ja"}, self, 400)
	expect(t, h, "DELETE", "/api/account", j{"password": "falsch123", "confirm": "LÖSCHEN"}, self, 400)
	expect(t, h, "DELETE", "/api/account", j{"password": "geheim123", "confirm": "LÖSCHEN"}, self, 204)
	for _, who := range [][]*http.Cookie{user, self} {
		expect(t, h, "GET", "/api/auth/me", nil, who, 401)
	}
	for _, f := range files {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("Datei noch da: %s", f)
		}
	}
	var cars int
	db.QueryRow(`SELECT COUNT(*) FROM cars`).Scan(&cars)
	if cars != 0 {
		t.Errorf("Fahrzeuge: %d", cars)
	}
}

func TestRegistrationSwitch(t *testing.T) {
	h := newServer(t)
	admin := register(t, h, "admin@example.org")
	expect(t, h, "PUT", "/api/system/registration", j{"open": false}, admin, 204)
	if cfg := expect(t, h, "GET", "/api/auth/config", nil, nil, 200); !strings.Contains(cfg, `"allowSignup":false`) {
		t.Fatalf("config: %s", cfg)
	}
	// Bekannte und unbekannte Adresse: gleiche Antwort.
	for _, mail := range []string{"admin@example.org", "neu@example.org"} {
		expect(t, h, "POST", "/api/auth/register", j{"name": "N", "email": mail, "password": "geheim123"}, nil, 403)
	}
	expect(t, h, "POST", "/api/system/users", j{"name": "N", "email": "neu@example.org", "password": "vorlaeufig"}, admin, 201)
	expect(t, h, "POST", "/api/system/users", j{"name": "N", "email": "neu@example.org", "password": "vorlaeufig"}, admin, 409)
	temp := login(t, h, "neu@example.org", "vorlaeufig", 200)
	expect(t, h, "GET", "/api/cars", nil, temp, 403)
	expect(t, h, "PUT", "/api/system/registration", j{"open": true}, admin, 204)
	register(t, h, "offen@example.org")

	// Die Umgebungsvariable gewinnt, außer für den ersten Benutzer.
	locked := New(Deps{DB: storagetest.Open(t), Config: config.Config{DataDir: t.TempDir()}})
	first := register(t, locked, "erster@example.org")
	expect(t, locked, "POST", "/api/auth/register", j{"name": "N", "email": "x@example.org", "password": "geheim123"}, nil, 403)
	expect(t, locked, "PUT", "/api/system/registration", j{"open": true}, first, 409)
	if list := expect(t, locked, "GET", "/api/system/users", nil, first, 200); !strings.Contains(list, `"locked":true`) {
		t.Fatalf("list: %s", list)
	}
}
