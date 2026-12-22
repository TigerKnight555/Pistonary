package maint

import "testing"

func TestForecast(t *testing.T) {
	date := func(s string) *string { return &s }
	km := func(v float64) *float64 { return &v }
	for name, c := range map[string]struct {
		st     Status
		perDay float64
		want   string // "" = nil
	}{
		"ohne Fälligkeit":   {Status{}, 40, ""},
		"nur Datum":         {Status{DueDate: date("2027-03-01")}, 40, "2027-03-01"},
		"km früher":         {Status{DueDate: date("2027-03-01"), RemainingKm: km(400)}, 40, "2027-01-11"},
		"Datum früher":      {Status{DueDate: date("2027-01-05"), RemainingKm: km(4000)}, 40, "2027-01-05"},
		"nur km":            {Status{RemainingKm: km(100)}, 10, "2027-01-11"},
		"km überschritten":  {Status{RemainingKm: km(-100)}, 10, "2026-12-22"},
		"ohne Fahrleistung": {Status{RemainingKm: km(100)}, 0, ""},
		"zu weit":           {Status{RemainingKm: km(1e9)}, 0.1, ""},
	} {
		got := ""
		if p := Forecast(c.st, c.perDay, "2027-01-01"); p != nil {
			got = *p
		}
		if got != c.want {
			t.Errorf("%s: %q, erwartet %q", name, got, c.want)
		}
	}
}
