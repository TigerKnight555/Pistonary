package remind

import (
	"testing"
	"time"
)

func TestIsDue(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("keine Zeitzonendaten")
	}
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for name, c := range map[string]struct {
		send, last, now string
		want            bool
	}{
		"vor der Zeit":      {"08:00", "2026-03-01", "2026-03-02 07:59", false},
		"zur Zeit":          {"08:00", "2026-03-01", "2026-03-02 08:00", true},
		"heute schon":       {"08:00", "2026-03-02", "2026-03-02 23:00", false},
		"neu, vor der Zeit": {"08:00", "", "2026-03-02 07:00", false},
		"verpasst":          {"08:00", "2026-02-27", "2026-03-02 07:00", true},
		"Uhrzeit fällt aus": {"02:30", "2026-03-28", "2026-03-29 03:30", true},
		"vor der Lücke":     {"02:30", "2026-03-28", "2026-03-29 01:59", false},
		"doppelte Stunde":   {"02:30", "2026-10-25", "2026-10-25 02:30", false},
	} {
		got := isDue(config{Time: c.send, LastRunDay: c.last}, at(c.now))
		if got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestRetryAfter(t *testing.T) {
	for want, got := range map[time.Duration]time.Duration{
		1500 * time.Millisecond: retryAfter("", []byte(`{"retry_after":1.5}`)),
		7 * time.Second:         retryAfter("7", nil),
		time.Minute:             retryAfter("x", nil),
		time.Hour:               retryAfter("999999", nil),
	} {
		if got != want {
			t.Errorf("%v statt %v", got, want)
		}
	}
}

func TestEscape(t *testing.T) {
	got := escape("@here <@1>\n# *x* [a](b)")
	if want := "@\u200bhere <\u200b@\u200b1\\> \\# \\*x\\* \\[a\\]\\(b\\)"; got != want {
		t.Errorf("%q", got)
	}
}
