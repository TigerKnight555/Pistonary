package server

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
	"github.com/TigerKnight555/Pistonary/internal/undo"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

func maintTypes(t *testing.T, h http.Handler, who []*http.Cookie) map[string]int64 {
	t.Helper()
	var types []struct {
		ID  int64
		Key string
	}
	caller(t, h)("GET", "/api/maintenance/types", nil, who, 200, &types)
	out := map[string]int64{}
	for _, x := range types {
		out[x.Key] = x.ID
	}
	return out
}

func TestCatalogAndShopping(t *testing.T) {
	h := newServer(t)
	call := caller(t, h)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")
	car := createCar(t, h, a)
	base := fmt.Sprintf("/api/cars/%d", car)
	oil := maintTypes(t, h, a)["oil_change"]

	type part struct {
		ID      int64
		TypeID  *int64
		Numbers []struct{ Brand, Number string }
	}
	var p part
	call("POST", base+"/catalog", obj{"name": "Ölfilter", "typeId": oil, "oemNo": "90915-10001",
		"numbers": []obj{{"brand": "Mann", "number": "W 68/3"}, {"brand": "", "number": ""}}}, a, 201, &p)
	if len(p.Numbers) != 1 || p.TypeID == nil {
		t.Fatalf("Teil: %+v", p)
	}
	call("POST", base+"/catalog", obj{"name": " "}, a, 400, nil)
	call("POST", base+"/catalog", obj{"name": "x", "typeId": 999999}, a, 400, nil)
	call("POST", base+"/catalog", obj{"name": "x", "numbers": []obj{{"brand": "Mann"}}}, a, 400, nil)
	call("GET", base+"/catalog", nil, b, 404, nil)
	call("PUT", fmt.Sprintf("/api/catalog/%d", p.ID), obj{"name": "x"}, b, 404, nil)
	call("PUT", fmt.Sprintf("/api/catalog/%d", p.ID), obj{"name": "Ölfilter", "numbers": []obj{{"number": "1"}, {"number": "2"}}}, a, 200, nil)
	var parts []part
	call("GET", base+"/catalog", nil, a, 200, &parts)
	if len(parts) != 1 || len(parts[0].Numbers) != 2 || parts[0].TypeID != nil {
		t.Fatalf("Katalog: %+v", parts)
	}

	type item struct {
		ID   int64
		Name string
		Done bool
	}
	add := func(name, no string) item {
		var i item
		call("POST", base+"/shopping", obj{"name": name, "partNo": no}, a, 201, &i)
		return i
	}
	add("Filter vom Händler", "90915 10001") // trifft über die Nummer
	add("Dichtring", "")                     // trifft über den Namen
	add("Motoröl", "X1")                     // andere Nummer: bleibt offen
	add("Zündkerzen", "")                    // nicht verbaut
	call("GET", base+"/shopping", nil, b, 404, nil)
	call("DELETE", base+"/shopping/done", obj{}, b, 404, nil)

	done := func() map[string]bool {
		var items []item
		call("GET", base+"/shopping", nil, a, 200, &items)
		out := map[string]bool{}
		for _, i := range items {
			out[i.Name] = i.Done
		}
		return out
	}
	visit := obj{"date": time.Now().Format(time.DateOnly), "items": []obj{{"typeId": oil}}, "parts": []obj{
		{"name": "Ölfilter", "partNo": "90915-10001"}, {"name": "DICHTRING", "partNo": "7"}, {"name": "Motoröl", "partNo": "X2"}}}
	var v struct{ ID int64 }
	call("POST", base+"/visits", visit, a, 201, &v)
	got := done()
	if !got["Filter vom Händler"] || !got["Dichtring"] || got["Motoröl"] || got["Zündkerzen"] {
		t.Fatalf("abgehakt: %v", got)
	}
	// Unverändert erneut speichern hakt nichts ab, was neu auf der Liste steht.
	add("Ölfilter", "")
	call("PUT", fmt.Sprintf("/api/visits/%d", v.ID), visit, a, 200, nil)
	if done()["Ölfilter"] {
		t.Fatal("beim erneuten Speichern abgehakt")
	}
	call("DELETE", base+"/shopping/done", obj{}, a, 204, nil)
	if got := done(); len(got) != 3 {
		t.Fatalf("nach dem Entfernen: %v", got)
	}

	// Export: neue Tabellen samt Nummern.
	export := httpxtest.Call(t, h, "GET", "/api/export", nil, a).Body.String()
	for _, want := range []string{`"catalogParts":[{`, `"numbers":[{`, `"shoppingItems":[{`, `"attachments":[]`, `"catalog_url":""`} {
		if !strings.Contains(export, want) {
			t.Errorf("Export ohne %s: %s", want, export)
		}
	}
}

// Ein Tippfehler in einem alten Termin und ein nachgetragener Termin (älter als
// 30 Tage) haken nichts auf der aktuellen Liste ab.
func TestShoppingOldVisits(t *testing.T) {
	h := newServer(t)
	call := caller(t, h)
	a := register(t, h, "a@example.org")
	base := fmt.Sprintf("/api/cars/%d", createCar(t, h, a))
	oil := maintTypes(t, h, a)["oil_change"]
	done := func() (n int) {
		var items []struct{ Done bool }
		call("GET", base+"/shopping", nil, a, 200, &items)
		for _, i := range items {
			if i.Done {
				n++
			}
		}
		return n
	}
	visit := func(days int, part, no string) obj {
		return obj{"date": time.Now().AddDate(0, 0, -days).Format(time.DateOnly), "items": []obj{{"typeId": oil}},
			"parts": []obj{{"name": part, "partNo": no}}}
	}
	call("POST", base+"/shopping", obj{"name": "Ölfilter", "partNo": "A1"}, a, 201, nil)
	var v struct{ ID int64 }
	call("POST", base+"/visits", visit(31, "Ölfilter", "A1"), a, 201, &v)
	if done() != 0 {
		t.Fatal("nachgetragener Termin hat abgehakt")
	}
	call("PUT", fmt.Sprintf("/api/visits/%d", v.ID), visit(31, "Oelfilter (Mann)", "a-1"), a, 200, nil)
	if done() != 0 {
		t.Fatal("Tippfehlerkorrektur hat abgehakt")
	}
	call("POST", base+"/visits", visit(30, "Ölfilter", "A1"), a, 201, nil)
	if done() != 1 {
		t.Fatal("Termin vor 30 Tagen hat nicht abgehakt")
	}
}

// Derselbe Schlüssel liefert die vorhandene Zeile; fremde Schlüssel verraten nichts.
func TestIdempotencyKeys(t *testing.T) {
	h := newServer(t)
	call := caller(t, h)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")
	car, other, foreign := createCar(t, h, a), createCar(t, h, a), createCar(t, h, b)
	oil := maintTypes(t, h, a)["oil_change"]
	const key = "3f2b8c1a-0000-4000-8000-000000000001"
	visit := obj{"date": "2026-04-01", "key": key, "items": []obj{{"typeId": oil}}}
	create := func(carID int64, who []*http.Cookie, body obj) int64 {
		var v struct{ ID int64 }
		call("POST", fmt.Sprintf("/api/cars/%d/visits", carID), body, who, 201, &v)
		return v.ID
	}
	var todo struct{ ID int64 }
	call("POST", fmt.Sprintf("/api/cars/%d/todos", car), obj{"title": "Öl"}, a, 201, &todo)
	visit["todoId"] = todo.ID
	first := create(car, a, visit)
	if again := create(car, a, visit); again != first {
		t.Fatalf("Termin doppelt: %d %d", first, again)
	}
	delete(visit, "todoId")
	call("POST", fmt.Sprintf("/api/cars/%d/visits", car), visit, b, 404, nil)
	if id := create(other, a, visit); id == first {
		t.Fatal("Schlüssel gilt über Fahrzeuge hinweg")
	}
	if id := create(foreign, b, visit); id == first {
		t.Fatal("Schlüssel gilt über Benutzer hinweg")
	}
	delete(visit, "key")
	if create(car, a, visit) == create(car, a, visit) {
		t.Fatal("ohne Schlüssel nicht angelegt")
	}
	visit["key"] = "x y"
	call("POST", fmt.Sprintf("/api/cars/%d/visits", car), visit, a, 400, nil)

	var jpg bytes.Buffer
	jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 40, 20)), nil)
	upload := func(path string, who []*http.Cookie, want int) string {
		rec := post(h, path, "image/jpeg", jpg.Bytes(), who)
		if rec.Code != want {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	path := fmt.Sprintf("/api/visits/%d/attachments?key=%s", first, key)
	one := upload(path, a, 201)
	for range 9 {
		upload(fmt.Sprintf("/api/visits/%d/attachments", first), a, 201)
	}
	// Auch ein voller Termin beantwortet die Wiederholung.
	if two := upload(path, a, 201); two != one {
		t.Fatalf("Bild doppelt: %s %s", one, two)
	}
	upload(path, b, 404)
	second := create(car, a, obj{"date": "2026-04-01", "items": []obj{{"typeId": oil}}})
	if two := upload(fmt.Sprintf("/api/visits/%d/attachments?key=%s", second, key), a, 201); two == one {
		t.Fatal("Schlüssel gilt über Termine hinweg")
	}
	plates := fmt.Sprintf("/api/cars/%d/plates?key=%s", car, key)
	if p := upload(plates, a, 201); upload(plates, a, 201) != p || p == one {
		t.Fatalf("Typenschild doppelt: %s", p)
	}
	upload(plates, b, 404)
	upload(fmt.Sprintf("/api/cars/%d/plates?key=x%%20y", car), a, 400)

	export := httpxtest.Call(t, h, "GET", "/api/export", nil, a).Body.String()
	if strings.Contains(export, "idem_key") || strings.Contains(export, key) {
		t.Errorf("Schlüssel im Export: %s", export)
	}
}

func TestCatalogURL(t *testing.T) {
	h := newServer(t)
	call := caller(t, h)
	a := register(t, h, "a@example.org")
	path := fmt.Sprintf("/api/cars/%d", createCar(t, h, a))
	for _, bad := range []string{"javascript:alert(1)", "ftp://x.de", "amayama.com", "https://"} {
		call("PUT", path, obj{"manufacturer": "VW", "model": "Golf", "catalogUrl": bad}, a, 400, nil)
	}
	var car struct{ CatalogURL string }
	call("PUT", path, obj{"manufacturer": "VW", "model": "Golf", "catalogUrl": " https://example.org/katalog "}, a, 200, &car)
	// Älterer Client ohne den Schlüssel: der Link bleibt.
	call("PUT", path, obj{"manufacturer": "VW", "model": "Golf"}, a, 200, &car)
	if car.CatalogURL != "https://example.org/katalog" {
		t.Fatalf("Link: %q", car.CatalogURL)
	}
	call("PUT", path, obj{"manufacturer": "VW", "model": "Golf", "catalogUrl": ""}, a, 200, &car)
	if car.CatalogURL != "" {
		t.Fatalf("Link nicht geleert: %q", car.CatalogURL)
	}
}

func post(h http.Handler, path, contentType string, body []byte, cookies []*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAttachmentFlow(t *testing.T) {
	dir := t.TempDir()
	db := storagetest.Open(t)
	removed := undo.NewStore(db.DB, uploads.In(dir))
	h := New(Deps{DB: db, Config: config.Config{AllowSignup: true, DataDir: dir}, Undo: removed})
	call := caller(t, h)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")
	car := createCar(t, h, a)
	base := fmt.Sprintf("/api/cars/%d", car)
	oil := maintTypes(t, h, a)["oil_change"]
	files := func() int {
		e, err := os.ReadDir(string(uploads.In(dir)))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return len(e)
	}
	type att struct {
		ID      int64
		Kind    string
		Version string
	}
	newVisit := func() int64 {
		var v struct{ ID int64 }
		call("POST", base+"/visits", obj{"date": "2026-04-01", "items": []obj{{"typeId": oil}}}, a, 201, &v)
		return v.ID
	}
	visit, second := newVisit(), newVisit()
	var jpg bytes.Buffer
	jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 2400, 1200)), nil)
	path := fmt.Sprintf("/api/visits/%d/attachments", visit)

	for name, c := range map[string]struct {
		path, ct string
		body     []byte
		cookies  []*http.Cookie
		want     int
	}{
		"ohne Login":  {path, "image/jpeg", jpg.Bytes(), nil, 401},
		"fremd":       {path, "image/jpeg", jpg.Bytes(), b, 404},
		"fremd Typ":   {base + "/plates", "image/jpeg", jpg.Bytes(), b, 404},
		"text":        {path, "text/plain", jpg.Bytes(), a, 415},
		"multipart":   {path, "multipart/form-data; boundary=x", jpg.Bytes(), a, 415},
		"json":        {path, "application/json", []byte("{}"), a, 415},
		"andere URL":  {base + "/visits", "image/jpeg", jpg.Bytes(), a, 415},
		"Art":         {path + "?kind=car_image", "image/jpeg", jpg.Bytes(), a, 400},
		"kein Bild":   {path, "image/jpeg", []byte("hallo"), a, 400},
		"zu groß":     {path, "image/jpeg", make([]byte, 10<<20+1), a, 413},
		"kein Termin": {"/api/visits/999/attachments", "image/jpeg", jpg.Bytes(), a, 404},
	} {
		if rec := post(h, c.path, c.ct, c.body, c.cookies); rec.Code != c.want {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if files() != 0 {
		t.Fatalf("Dateien nach Fehlern: %d", files())
	}
	for i := range 10 {
		if rec := post(h, path+"?kind=invoice", "image/jpeg", jpg.Bytes(), a); rec.Code != 201 {
			t.Fatalf("Upload %d: %d %s", i, rec.Code, rec.Body)
		}
	}
	if rec := post(h, path, "image/jpeg", jpg.Bytes(), a); rec.Code != 400 || !strings.Contains(rec.Body.String(), "höchstens 10") {
		t.Fatalf("elftes Bild: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, fmt.Sprintf("/api/visits/%d/attachments", second), "image/jpeg", jpg.Bytes(), a); rec.Code != 201 {
		t.Fatalf("zweiter Termin: %d %s", rec.Code, rec.Body)
	}
	for i := range 6 {
		want := 201
		if i == 5 {
			want = 400
		}
		if rec := post(h, base+"/plates", "image/jpeg", jpg.Bytes(), a); rec.Code != want {
			t.Fatalf("Typenschild %d: %d %s", i, rec.Code, rec.Body)
		}
	}
	if files() != 16 {
		t.Fatalf("Dateien: %d", files())
	}

	var v struct{ Attachments []att }
	call("GET", fmt.Sprintf("/api/visits/%d", visit), nil, a, 200, &v)
	var plates []att
	call("GET", base+"/plates", nil, a, 200, &plates)
	call("GET", base+"/plates", nil, b, 404, nil)
	if len(v.Attachments) != 10 || v.Attachments[0].Kind != "invoice" || len(plates) != 5 {
		t.Fatalf("Listen: %+v %+v", v, plates)
	}
	one := fmt.Sprintf("/api/attachments/%d", v.Attachments[0].ID)
	rec := httpxtest.Call(t, h, "GET", one+"?v="+v.Attachments[0].Version, nil, a)
	cfg, _, err := image.DecodeConfig(rec.Body)
	if rec.Code != 200 || err != nil || cfg.Width != 2000 || cfg.Height != 1000 ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("Bild: %d %v %+v %v", rec.Code, err, cfg, rec.Header())
	}
	if rec := httpxtest.Call(t, h, "GET", one, nil, a); rec.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("ohne Version dauerhaft gespeichert: %v", rec.Header())
	}
	call("GET", one, nil, b, 404, nil)
	call("DELETE", one, obj{}, b, 404, nil)
	call("DELETE", one, obj{}, a, 204, nil)
	call("GET", one, nil, a, 404, nil)
	call("DELETE", fmt.Sprintf("/api/attachments/%d", plates[0].ID), obj{}, a, 204, nil)
	if files() != 14 {
		t.Fatalf("nach dem Löschen: %d", files())
	}

	count := func() (n int) {
		if err := db.QueryRow(`SELECT COUNT(*) FROM attachments`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	call("DELETE", fmt.Sprintf("/api/visits/%d", visit), obj{}, a, 204, nil)
	// Solange "Rückgängig" möglich ist, bleiben die Dateien liegen.
	if files() != 14 || count() != 5 {
		t.Fatalf("vor Ablauf der Frist: %d Dateien, %d Zeilen", files(), count())
	}
	removed.Flush()
	if files() != 5 || count() != 5 {
		t.Fatalf("nach Termin: %d Dateien, %d Zeilen", files(), count())
	}
	call("DELETE", base, obj{}, a, 204, nil)
	if files() != 0 || count() != 0 {
		t.Fatalf("nach Fahrzeug: %d Dateien, %d Zeilen", files(), count())
	}
}
