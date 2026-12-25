package server

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeMail struct {
	ready bool
	err   error
	sent  []string
}

func (m *fakeMail) Ready(context.Context) bool { return m.ready }
func (m *fakeMail) SendTo(_ context.Context, userID int64, subject, text string) error {
	if m.err == nil {
		m.sent = append(m.sent, text)
	}
	return m.err
}
func (m *fakeMail) take() []string { s := m.sent; m.sent = nil; return s }

func TestRemindersByMail(t *testing.T) {
	k := newKomfort(t)
	m := &fakeMail{}
	k.r.Mail = m
	k.oil(t, k.day(-300), k.day(5))
	put := func(body j, want int) string {
		t.Helper()
		body["time"], body["maint"], body["todos"], body["tires"] = "08:00", true, true, true
		return expect(t, k.h, "PUT", "/api/reminders", body, k.a, want)
	}
	put(j{"channel": "email"}, 400) // nicht eingerichtet
	put(j{"channel": "sms"}, 400)
	m.ready = true
	if got := put(j{"channel": "email", "resetCode": true}, 200); !strings.Contains(got, `"channel":"email"`) || !strings.Contains(got, `"resetCode":false`) {
		t.Fatal(got)
	}

	// Scheitert der Versand, folgt später ein neuer Versuch.
	m.err = errors.New("kaputt")
	k.tick(t)
	if got := expect(t, k.h, "GET", "/api/reminders", nil, k.a, 200); !strings.Contains(got, `"warning":"kaputt"`) {
		t.Fatal(got)
	}
	m.err = nil
	k.now = k.now.Add(61 * 60 * 1e9)
	if d := k.tick(t); len(d) != 0 {
		t.Fatal("trotz E-Mail an Discord", d)
	}
	got := m.take()
	if len(got) != 1 || !strings.Contains(got[0], "Motoröl + Ölfilter – bald fällig: fällig am") || strings.ContainsAny(got[0], "*_\\\u200b") {
		t.Fatalf("%q", got)
	}
	k.tick(t)
	if got := m.take(); len(got) != 0 {
		t.Fatal("doppelt", got)
	}
	expect(t, k.h, "POST", "/api/reminders/test", nil, k.a, 200)
	if got := m.take(); len(got) != 1 {
		t.Fatal(got)
	}

	// Zurück zu Discord braucht wieder eine Adresse und beginnt von vorn.
	put(j{"channel": "discord"}, 400)
	put(j{"channel": "discord", "webhookUrl": hook}, 200)
	if d := k.tick(t); len(d) != 1 || len(m.take()) != 0 {
		t.Fatal("Discord nach Wechsel", d)
	}
	// Eine alte Oberfläche ohne channel ändert den Weg nicht.
	if got := put(j{}, 200); !strings.Contains(got, `"channel":"discord"`) {
		t.Fatal(got)
	}
}
