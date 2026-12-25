package server

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

var codeIn = regexp.MustCompile("`([A-Z2-9]{8})`")

func TestForgotPassword(t *testing.T) {
	k := newKomfort(t)
	b := register(t, k.h, "b@example.org")
	forgot := func(email string) {
		t.Helper()
		if body := expect(t, k.h, "POST", "/api/auth/forgot", j{"email": email}, nil, 202); body != "" {
			t.Fatalf("Antwort verrät etwas: %q", body)
		}
	}
	message := func(what string) string {
		t.Helper()
		for range 200 {
			if m := k.d.take(); len(m) == 1 {
				return m[0]
			} else if len(m) > 1 {
				t.Fatalf("%s: %q", what, m)
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%s: keine Nachricht", what)
		return ""
	}
	quiet := func(what string) {
		t.Helper()
		time.Sleep(150 * time.Millisecond)
		if m := k.d.take(); len(m) != 0 {
			t.Fatalf("%s: %q", what, m)
		}
	}
	requested := func() bool {
		t.Helper()
		return strings.Contains(expect(t, k.h, "GET", "/api/system/users", nil, k.a, 200), `"resetRequested":true`)
	}
	reset := func(email, code, password string, want int) {
		t.Helper()
		expect(t, k.h, "POST", "/api/auth/reset", j{"email": email, "code": code, "password": password}, nil, want)
	}

	// Ohne Code: Vermerk und eine Nachricht an den Admin, aber nur einmal am Tag.
	k.setup(t)
	forgot("niemand@example.org")
	quiet("unbekanntes Konto")
	forgot(" B@example.org ")
	if m := message("Admin"); !strings.Contains(m, "example.org") || codeIn.MatchString(m) {
		t.Fatalf("Nachricht an den Admin: %q", m)
	}
	if !requested() {
		t.Fatal("Vermerk fehlt")
	}
	forgot("b@example.org")
	quiet("schon gemeldet")
	reset("b@example.org", "AAAAAAAA", "neuesgeheim", 400)
	expect(t, k.h, "POST", "/api/auth/login", j{"email": "b@example.org", "password": "geheim123"}, nil, 200)
	if requested() {
		t.Fatal("Vermerk trotz Anmeldung")
	}

	// Einschalten nur mit Passwort; ein neuer Kanal braucht es erneut.
	on := j{"webhookUrl": hook, "time": "08:00", "resetCode": true}
	expect(t, k.h, "PUT", "/api/reminders", on, b, 400)
	on["password"] = "falsch123"
	expect(t, k.h, "PUT", "/api/reminders", on, b, 400)
	on["password"] = "geheim123"
	if got := expect(t, k.h, "PUT", "/api/reminders", on, b, 200); !strings.Contains(got, `"resetCode":true`) {
		t.Fatal(got)
	}
	expect(t, k.h, "PUT", "/api/reminders", j{"time": "09:00"}, b, 200)
	expect(t, k.h, "PUT", "/api/reminders", j{"time": "09:00", "webhookUrl": hook + "x"}, b, 400)

	forgot("b@example.org")
	code := codeIn.FindStringSubmatch(message("Code"))
	if code == nil {
		t.Fatal("kein Code")
	}
	if requested() {
		t.Fatal("Admin gefragt, obwohl ein Code kam")
	}
	forgot("b@example.org")
	quiet("neuer Code innerhalb einer Minute")
	reset("a@example.org", code[1], "neuesgeheim", 400) // fremdes Konto
	reset("b@example.org", code[1], "kurz", 400)        // verbraucht den Code nicht
	reset("b@example.org", " "+strings.ToLower(code[1][:4])+"-"+code[1][4:], "neuesgeheim", 200)
	expect(t, k.h, "GET", "/api/auth/me", nil, b, 401) // alte Sitzung beendet
	reset("b@example.org", code[1], "nochmal123", 400) // nur einmal
	expect(t, k.h, "POST", "/api/auth/login", j{"email": "b@example.org", "password": "geheim123"}, nil, 401)
	expect(t, k.h, "POST", "/api/auth/login", j{"email": "b@example.org", "password": "neuesgeheim"}, nil, 200)

	// Discord antwortet nicht: dann hilft der Admin.
	k.db.Exec(`UPDATE discord_reminders SET error = 'x' WHERE user_id = 1`)
	k.d.answer(500)
	forgot("b@example.org")
	for i := 0; !requested(); i++ {
		if i > 200 {
			t.Fatal("kein Vermerk nach Fehler")
		}
		time.Sleep(10 * time.Millisecond)
	}
	expect(t, k.h, "PUT", "/api/system/users/2/password", j{"password": "vorlaeufig"}, k.a, 204)
	if requested() {
		t.Fatal("Vermerk nach dem Zurücksetzen")
	}
	// Anfragen sind je Konto und Absender begrenzt.
	for i := range 6 {
		want := 202
		if i == 5 {
			want = 429
		}
		expect(t, k.h, "POST", "/api/auth/forgot", j{"email": "x@example.org"}, nil, want)
	}
}
