package dates

import (
	"strings"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	defer func() { now = time.Now }()
	now = func() time.Time { return time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC) }

	for _, c := range []struct {
		date  string
		years int
		ok    bool
	}{
		{"1900-01-01", NextYear, true},
		{"1899-12-31", NextYear, false},
		{"2027-12-31", NextYear, true},
		{"2028-01-01", NextYear, false},
		{"2046-12-31", Due, true},
		{"2047-01-01", Due, false},
		{"1899-12-31", Due, false},
		{"0202-06-15", NextYear, false},
		{"2026-02-30", NextYear, false},
		{"15.06.2026", NextYear, false},
		{"", NextYear, false},
	} {
		if got := Check("Das Datum", c.date, c.years) == nil; got != c.ok {
			t.Errorf("%q (+%d): %v", c.date, c.years, got)
		}
		if got := InRange(c.date, c.years); got != c.ok {
			t.Errorf("InRange %q (+%d): %v", c.date, c.years, got)
		}
	}
	err := Check("Das Kaufdatum", "2028-01-01", NextYear)
	if want := "Das Kaufdatum muss zwischen dem 01.01.1900 und dem 31.12.2027 liegen."; err == nil || err.Error() != want {
		t.Errorf("Meldung: %v", err)
	}
	if err := Check("Das Datum", "x", NextYear); err == nil || !strings.Contains(err.Error(), "JJJJ-MM-TT") {
		t.Errorf("Format: %v", err)
	}
}
