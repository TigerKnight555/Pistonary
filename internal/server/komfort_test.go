package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/remind"
	"github.com/TigerKnight555/Pistonary/internal/storage"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

const hook = "https://discord.com/api/webhooks/123456/geheimesTOKEN-abcd"

// discord ist ein nachgebauter Webhook; echte Anfragen an Discord gibt es nie.
type discord struct {
	mu       sync.Mutex
	messages []string
	status   int // 0 = 204
	retry    float64
}

func (d *discord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var body struct {
		Content  string `json:"content"`
		Mentions struct {
			Parse []string `json:"parse"`
		} `json:"allowed_mentions"`
	}
	b, _ := io.ReadAll(r.Body)
	if json.Unmarshal(b, &body) != nil || body.Mentions.Parse == nil || len(body.Mentions.Parse) != 0 ||
		r.URL.Path != "/api/webhooks/123456/geheimesTOKEN-abcd" {
		w.WriteHeader(400)
		return
	}
	switch d.status {
	case 0:
		d.messages = append(d.messages, body.Content)
		w.WriteHeader(204)
	case 429:
		w.WriteHeader(429)
		fmt.Fprintf(w, `{"retry_after": %g}`, d.retry)
	default:
		w.WriteHeader(d.status)
	}
}

func (d *discord) take() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := d.messages
	d.messages = nil
	return out
}

func (d *discord) answer(status int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.status = status
}

type komfort struct {
	h     http.Handler
	db    *storage.DB
	d     *discord
	r     *remind.Service
	now   time.Time
	a     []*http.Cookie
	car   int64
	types map[string]int64
}

func newKomfort(t *testing.T) *komfort {
	k := &komfort{db: storagetest.Open(t), d: &discord{}, now: time.Now()}
	srv := httptest.NewServer(k.d)
	t.Cleanup(srv.Close)
	// Mittag, damit die Versandzeit 08:00 erreicht ist.
	y, m, day := k.now.Date()
	k.now = time.Date(y, m, day, 12, 0, 0, 0, time.Local)
	k.r = remind.New(k.db.DB, remind.Options{Base: srv.URL, Now: func() time.Time { return k.now }})
	k.h = New(Deps{DB: k.db, Config: config.Config{AllowSignup: true, DataDir: t.TempDir()}, Reminders: k.r})
	k.a = register(t, k.h, "a@example.org")
	k.car = newCar(t, k.h, k.a, j{"plate": "B-XY 123", "vin": "WVWZZZ1JZXW000001"})
	k.types = maintTypes(t, k.h, k.a)
	return k
}

func (k *komfort) day(offset int) string { return k.now.AddDate(0, 0, offset).Format(time.DateOnly) }

// oil erfasst einen Motoröl + Ölfilter, dessen nächster Termin due ist.
func (k *komfort) oil(t *testing.T, date, due string) {
	t.Helper()
	expect(t, k.h, "POST", fmt.Sprintf("/api/cars/%d/visits", k.car), j{"date": date,
		"items": []j{{"typeId": k.types["oil_change"], "dueDate": due, "costCents": 98765}}}, k.a, 201)
}

func (k *komfort) tick(t *testing.T) []string {
	t.Helper()
	k.r.Tick(t.Context())
	return k.d.take()
}

func (k *komfort) setup(t *testing.T) {
	t.Helper()
	expect(t, k.h, "PUT", "/api/reminders",
		j{"webhookUrl": hook, "maint": true, "todos": true, "tires": true, "time": "08:00"}, k.a, 200)
}

func TestReminders(t *testing.T) {
	k := newKomfort(t)
	k.oil(t, k.day(-400), k.day(-30))
	expect(t, k.h, "POST", fmt.Sprintf("/api/cars/%d/todos", k.car),
		j{"title": "@everyone **Bremsen** [x](http://böse.example)", "until": k.day(10)}, k.a, 201)
	for _, bad := range []string{"http://discord.com/api/webhooks/1/abcdefghijkl", "https://evil.example/api/webhooks/1/abcdefghijkl",
		"https://discord.com.evil.example/api/webhooks/1/abcdefghijkl", "https://user@discord.com/api/webhooks/1/abcdefghijkl",
		"https://discord.com:8443/api/webhooks/1/abcdefghijkl", "https://discord.com/api/webhooks/1/abcdefghijkl?x=1",
		"https://discord.com/api/webhooks/1/../../users", "https://discord.com/api/webhooks/1/abc%2Fdefghijkl"} {
		expect(t, k.h, "PUT", "/api/reminders", j{"webhookUrl": bad, "time": "08:00"}, k.a, 400)
	}
	expect(t, k.h, "PUT", "/api/reminders", j{"time": "08:00"}, k.a, 400)
	expect(t, k.h, "POST", "/api/reminders/test", j{}, k.a, 400)
	k.setup(t)
	for _, path := range []string{"/api/reminders", "/api/auth/me", "/api/export", "/api/reminders/preview"} {
		if body := expect(t, k.h, "GET", path, nil, k.a, 200); strings.Contains(body, "geheim") {
			t.Errorf("Webhook in %s: %s", path, body)
		}
	}
	if got := expect(t, k.h, "GET", "/api/reminders", nil, k.a, 200); !strings.Contains(got, `"hint":"abcd"`) {
		t.Errorf("Hinweis: %s", got)
	}

	// Vorläufiges Passwort: nichts.
	k.db.Exec(`UPDATE users SET must_change_password = 1`)
	if got := k.tick(t); len(got) != 0 {
		t.Fatalf("mit Passwortsperre: %v", got)
	}
	k.db.Exec(`UPDATE users SET must_change_password = 0`)

	got := k.tick(t)
	if len(got) != 1 || !strings.Contains(got[0], "sind eingerichtet") || !strings.Contains(got[0], "Motoröl + Ölfilter – überfällig") ||
		!strings.Contains(got[0], "bald fällig") || strings.Contains(got[0], "@everyone") || strings.Contains(got[0], "**Bremsen**") ||
		strings.Contains(got[0], "http://") || strings.Contains(got[0], "B-XY") {
		t.Fatalf("Übersicht: %q", got)
	}
	// Derselbe Tag und der nächste: nichts Neues.
	if got := k.tick(t); len(got) != 0 {
		t.Fatalf("zweiter Lauf: %v", got)
	}
	k.now = k.now.AddDate(0, 0, 1)
	if got := k.tick(t); len(got) != 0 {
		t.Fatalf("nächster Tag: %v", got)
	}
	// Die Vormerkung wird überfällig: genau sie, genau einmal.
	k.now = k.now.AddDate(0, 0, 10)
	got = k.tick(t)
	if len(got) != 1 || !strings.Contains(got[0], "Bremsen") || strings.Contains(got[0], "Motoröl + Ölfilter") {
		t.Fatalf("überfällig: %q", got)
	}
	// Erneut erledigt: ein neuer Zyklus.
	k.oil(t, k.day(-1), k.day(5))
	k.now = k.now.AddDate(0, 0, 1)
	if got = k.tick(t); len(got) != 1 || !strings.Contains(got[0], "Motoröl + Ölfilter – bald fällig") {
		t.Fatalf("neuer Zyklus: %q", got)
	}

	// Netzfehler: später noch einmal, keine Schleife, nichts als gesendet gemerkt.
	k.now = k.now.AddDate(0, 0, 10)
	k.d.answer(500)
	k.tick(t)
	k.d.answer(0)
	if got := k.tick(t); len(got) != 0 {
		t.Fatalf("sofort erneut: %v", got)
	}
	k.now = k.now.Add(2 * time.Hour)
	if got := k.tick(t); len(got) != 1 || !strings.Contains(got[0], "Motoröl + Ölfilter – überfällig") {
		t.Fatalf("Wiederholung: %q", got)
	}

	// Gelöschter Webhook: abgeschaltet mit Meldung, ohne die Adresse.
	k.oil(t, k.day(0), k.day(1))
	k.now = k.now.AddDate(0, 0, 1)
	k.d.answer(404)
	k.tick(t)
	state := expect(t, k.h, "GET", "/api/reminders", nil, k.a, 200)
	if !strings.Contains(state, "Discord kennt den Webhook nicht") || strings.Contains(state, "geheim") {
		t.Fatalf("Abschaltung: %s", state)
	}
	k.d.answer(0)
	k.now = k.now.AddDate(0, 0, 1)
	if got := k.tick(t); len(got) != 0 {
		t.Fatalf("abgeschaltet: %v", got)
	}
	// Ein gelungener Test hebt die Abschaltung auf; die Testnachrichten sind begrenzt.
	expect(t, k.h, "POST", "/api/reminders/test", j{}, k.a, 200)
	expect(t, k.h, "POST", "/api/reminders/test", j{}, k.a, 200)
	k.d.answer(429)
	k.d.retry = 3600
	expect(t, k.h, "POST", "/api/reminders/test", j{}, k.a, 502)
	expect(t, k.h, "POST", "/api/reminders/test", j{}, k.a, 429)
	k.d.answer(0)
	k.d.take()

	// Nach einer Wiederherstellung wird der Stand still übernommen.
	k.oil(t, k.day(0), k.day(-1))
	k.db.Exec(`UPDATE discord_reminders SET rebaseline = 1`)
	k.now = k.now.AddDate(0, 0, 1)
	if got := append(k.tick(t), k.tick(t)...); len(got) != 0 {
		t.Fatalf("nach Wiederherstellung: %v", got)
	}

	expect(t, k.h, "DELETE", "/api/reminders", j{}, k.a, 204)
	var n int
	k.db.QueryRow(`SELECT COUNT(*) FROM discord_reminders`).Scan(&n)
	if n != 0 {
		t.Fatal("Webhook noch da")
	}
}

func TestReminderCatchUpAndSplit(t *testing.T) {
	k := newKomfort(t)
	k.setup(t)
	if got := k.tick(t); len(got) != 1 || !strings.Contains(got[0], "nichts an") {
		t.Fatalf("erste Übersicht: %q", got)
	}
	for i := range 90 {
		expect(t, k.h, "POST", fmt.Sprintf("/api/cars/%d/todos", k.car),
			j{"title": fmt.Sprintf("%02d %s", i, strings.Repeat("ä", 150)), "until": k.day(1)}, k.a, 201)
	}
	// Der Server war tagelang aus: vor der Uhrzeit wird einmal nachgeholt.
	k.now = k.now.AddDate(0, 0, 5).Add(-10 * time.Hour)
	got := k.tick(t)
	if len(got) != 5 || !strings.Contains(got[4], "weitere") {
		t.Fatalf("Aufteilung: %d Nachrichten", len(got))
	}
	for _, m := range got {
		if len([]rune(m)) > 2000 {
			t.Errorf("zu lang: %d", len([]rune(m)))
		}
	}
	k.now = k.now.Add(10 * time.Hour)
	if got := k.tick(t); len(got) != 0 {
		t.Fatalf("zweiter Lauf am Tag: %d", len(got))
	}
}

func TestCalendarFeed(t *testing.T) {
	k := newKomfort(t)
	k.oil(t, k.day(-400), k.day(-30))
	expect(t, k.h, "POST", fmt.Sprintf("/api/cars/%d/todos", k.car),
		j{"title": "Bremsen; vorn, links \\ " + strings.Repeat("ü", 100), "until": k.day(10), "notes": "intern"}, k.a, 201)
	if got := expect(t, k.h, "GET", "/api/calendar", nil, k.a, 200); !strings.Contains(got, `"active":false`) {
		t.Fatalf("Vorgabe: %s", got)
	}
	create := func() string {
		var v struct{ Token string }
		json.Unmarshal([]byte(expect(t, k.h, "POST", "/api/calendar", j{}, k.a, 201)), &v)
		return "/kalender/" + v.Token + ".ics"
	}
	path := create()
	rec := httpxtest.Call(t, k.h, "GET", path, nil, nil)
	body := rec.Body.String()
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/calendar; charset=utf-8" ||
		rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Header().Get("X-Robots-Tag"), "noindex") {
		t.Fatalf("Feed: %d %v", rec.Code, rec.Header())
	}
	for _, line := range strings.Split(strings.TrimSuffix(body, "\r\n"), "\r\n") {
		if len(line) > 75 || strings.Contains(line, "\n") || !strings.ContainsRune(line, ':') && !strings.HasPrefix(line, " ") {
			t.Errorf("Zeile: %q", line)
		}
	}
	plain := strings.ReplaceAll(body, "\r\n ", "")
	for _, want := range []string{"BEGIN:VCALENDAR", "X-WR-CALNAME:Pistonary", "DTSTART;VALUE=DATE:" + strings.ReplaceAll(k.day(-30), "-", ""),
		"Motoröl + Ölfilter fällig – Toyota Celica", `Bremsen\; vorn\, links \\ ` + strings.Repeat("ü", 100), "UID:maint-"} {
		if !strings.Contains(plain, want) {
			t.Errorf("fehlt: %s\n%s", want, plain)
		}
	}
	for _, secret := range []string{"B-XY", "WVWZZZ", "987", "example.org", "intern"} {
		if strings.Contains(plain, secret) {
			t.Errorf("verrät %q", secret)
		}
	}
	var stored string
	k.db.QueryRow(`SELECT token_hash FROM calendar_feeds`).Scan(&stored)
	if strings.Contains(path, stored) {
		t.Error("Token im Klartext gespeichert")
	}
	fresh := create()
	for _, gone := range []string{path, "/kalender/x.ics", "/kalender/" + strings.Repeat("A", 43) + ".ics"} {
		if rec := httpxtest.Call(t, k.h, "GET", gone, nil, nil); rec.Code != 404 || rec.Body.String() != "Nicht gefunden.\n" {
			t.Errorf("%s: %d %q", gone, rec.Code, rec.Body)
		}
	}
	expect(t, k.h, "GET", fresh, nil, nil, 200)
	expect(t, k.h, "DELETE", "/api/calendar", j{}, k.a, 204)
	expect(t, k.h, "GET", fresh, nil, nil, 404)
}

func TestUndo(t *testing.T) {
	dir := t.TempDir()
	db := storagetest.Open(t)
	h := New(Deps{DB: db, Config: config.Config{AllowSignup: true, DataDir: dir}})
	a, b := register(t, h, "a@example.org"), register(t, h, "b@example.org")
	car := newCar(t, h, a, nil)
	base := fmt.Sprintf("/api/cars/%d", car)
	types := maintTypes(t, h, a)
	create := func(path string, body j) int64 {
		var v struct{ ID int64 }
		json.Unmarshal([]byte(expect(t, h, "POST", path, body, a, 201)), &v)
		return v.ID
	}
	tire := create(base+"/tires", j{"name": "Winter", "season": "winter"})
	visit := create(base+"/visits", j{"date": "2026-04-01", "parts": []j{{"name": "Filter"}},
		"items": []j{{"typeId": types["tire_change"], "tireSeason": "winter", "tireSetId": tire}}})
	var jpg bytes.Buffer
	jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 100, 100)), nil)
	if rec := post(h, fmt.Sprintf("/api/visits/%d/attachments", visit), "image/jpeg", jpg.Bytes(), a); rec.Code != 201 {
		t.Fatal(rec.Body)
	}
	part := create(base+"/catalog", j{"name": "Ölfilter", "numbers": []j{{"brand": "Mann", "number": "W1"}}})
	shop := create(base+"/shopping", j{"name": "Öl", "done": true})
	items := map[string]string{
		fmt.Sprintf("/api/refuelings/%d", create(base+"/refuelings",
			j{"date": "2026-04-01", "liters": 40, "priceCents": 7000, "mileageKm": 1000})): base + "/refuelings",
		fmt.Sprintf("/api/visits/%d", visit):                                                                                            base + "/maintenance",
		fmt.Sprintf("/api/todos/%d", create(base+"/todos", j{"title": "Rost"})):                                                         base + "/todos",
		fmt.Sprintf("/api/events/%d", create(base+"/events", j{"title": "Unfall", "type": "accident", "date": "2026-01-01"})):           base + "/events",
		fmt.Sprintf("/api/expenses/%d", create(base+"/expenses", j{"description": "Matten", "amountCents": 100, "date": "2026-01-01"})): base + "/expenses",
		fmt.Sprintf("/api/tires/%d", tire):                                                                                              base + "/tires",
		fmt.Sprintf("/api/catalog/%d", part):                                                                                            base + "/catalog",
		fmt.Sprintf("/api/shopping/%d", shop):                                                                                           base + "/shopping",
		base + "/shopping/done":                                                                                                         base + "/shopping",
		fmt.Sprintf("/api/equipment/%d", create(base+"/equipment", j{"name": "AHK", "state": "original"})):                              base + "/equipment",
	}
	remove := func(path string, who []*http.Cookie) string {
		t.Helper()
		rec := httpxtest.Call(t, h, "DELETE", path, j{}, who)
		if rec.Code != 204 {
			t.Fatalf("DELETE %s: %d %s", path, rec.Code, rec.Body)
		}
		return rec.Header().Get("X-Undo-Token")
	}
	for path, list := range items {
		before := expect(t, h, "GET", list, nil, a, 200)
		if rec := httpxtest.Call(t, h, "DELETE", path, j{}, b); rec.Header().Get("X-Undo-Token") != "" {
			t.Fatalf("%s: Schlüssel für Fremde", path)
		}
		token := remove(path, a)
		if token == "" {
			t.Fatalf("%s: ohne Schlüssel", path)
		}
		if expect(t, h, "GET", list, nil, a, 200) == before {
			t.Fatalf("%s: nicht gelöscht", path)
		}
		expect(t, h, "POST", "/api/undo/"+token, j{}, b, 409)
		expect(t, h, "POST", "/api/undo/"+token, j{}, a, 204)
		if after := expect(t, h, "GET", list, nil, a, 200); after != before {
			t.Errorf("%s: anders als vorher:\n%s\n%s", path, before, after)
		}
		expect(t, h, "POST", "/api/undo/"+token, j{}, a, 204) // Wiederholung: kein zweiter Eintrag
		if again := expect(t, h, "GET", list, nil, a, 200); again != before {
			t.Errorf("%s: doppelt: %s", path, again)
		}
	}
	if e, _ := os.ReadDir(string(uploads.In(dir))); len(e) != 1 {
		t.Errorf("Dateien: %d", len(e))
	}
	// Wurde das Fahrzeug inzwischen gelöscht, kommt nichts zurück.
	token := remove(fmt.Sprintf("/api/visits/%d", visit), a)
	expect(t, h, "DELETE", base, j{}, a, 204)
	expect(t, h, "POST", "/api/undo/"+token, j{}, a, 409)
}

func TestRefuelingKey(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	path := fmt.Sprintf("/api/cars/%d/refuelings", newCar(t, h, a, nil))
	body := j{"date": "2026-04-01", "liters": 40, "priceCents": 7000, "mileageKm": 1000, "key": "abcdefgh-1234"}
	first := expect(t, h, "POST", path, body, a, 201)
	if again := expect(t, h, "POST", path, body, a, 201); again != first {
		t.Errorf("Wiederholung: %s %s", first, again)
	}
	body["liters"] = 41
	expect(t, h, "POST", path, body, a, 409)
	body["key"] = "kurz"
	expect(t, h, "POST", path, body, a, 400)
	if list := expect(t, h, "GET", path, nil, a, 200); strings.Count(list, `"id"`) != 1 || strings.Contains(list, "abcdefgh") {
		t.Errorf("Liste: %s", list)
	}
}

func TestFrontendHeaders(t *testing.T) {
	h := New(Deps{DB: storagetest.Open(t), Config: config.Config{DataDir: t.TempDir()}, Frontend: fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html>")}, "sw.js": {Data: []byte("//")}, "assets/a.js": {Data: []byte("//")},
	}})
	for path, cache := range map[string]string{"/": "no-cache", "/sw.js": "no-cache",
		"/assets/a.js": "public, max-age=31536000, immutable"} {
		rec := httpxtest.Call(t, h, "GET", path, nil, nil)
		if rec.Header().Get("Cache-Control") != cache || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'self'") {
			t.Errorf("%s: %v", path, rec.Header())
		}
	}
}
