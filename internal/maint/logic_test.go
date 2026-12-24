package maint

import "testing"

func i64(v int64) *int64     { return &v }
func f64(v float64) *float64 { return &v }
func str(v string) *string   { return &v }
func boolp(v bool) *bool     { return &v }

const today = "2026-06-15"

func TestEvaluateWithRecords(t *testing.T) {
	iv := Interval{Km: i64(10000), Months: i64(12), Active: true}
	cases := []struct {
		name    string
		date    string
		km      float64
		current float64
		iv      Interval
		dueDate *string
		dueKm   *float64
		want    string
	}{
		{"ok", "2026-05-01", 50000, 51000, iv, nil, nil, StatusOK},
		{"bald nach Datum", "2025-07-15", 50000, 51000, iv, nil, nil, StatusSoon},
		{"31 Tage sind noch ok", "2025-07-16", 50000, 51000, iv, nil, nil, StatusOK},
		{"bald nach km", "2026-05-01", 50000, 59000, iv, nil, nil, StatusSoon},
		{"1001 km sind noch ok", "2026-05-01", 50000, 58999, iv, nil, nil, StatusOK},
		{"überfällig heute", "2025-06-15", 50000, 51000, iv, nil, nil, StatusOverdue},
		{"überfällig km", "2026-05-01", 50000, 60000, iv, nil, nil, StatusOverdue},
		{"manuelles Datum", "2026-05-01", 50000, 51000, iv, str("2026-06-01"), nil, StatusOverdue},
		{"manuelle km", "2026-05-01", 50000, 51000, iv, nil, f64(51500), StatusSoon},
		{"deaktiviert", "2000-01-01", 1, 99999, Interval{Km: i64(1), Active: false}, nil, nil, StatusOK},
		{"ohne Intervall", "2000-01-01", 1, 99999, Interval{Active: true, Custom: true}, nil, nil, StatusOK},
	}
	for _, c := range cases {
		st := Evaluate(Evaluation{Key: "x", Interval: c.iv, Today: today,
			Records: []Record{{Date: c.date, MileageKm: f64(c.km), DueDate: c.dueDate, DueKm: c.dueKm}},
			Points:  []Point{{Date: today, MileageKm: f64(c.current)}}})
		if st.Status != c.want {
			t.Errorf("%s: %s, erwartet %s (%+v)", c.name, st.Status, c.want, st)
		}
		if manual := c.dueDate != nil || c.dueKm != nil; st.Manual != manual {
			t.Errorf("%s: manual %v", c.name, st.Manual)
		}
	}
}

func TestLatestRecordWins(t *testing.T) {
	st := Evaluate(Evaluation{Key: "x", Interval: Interval{Months: i64(1), Active: true}, Today: today,
		Records: []Record{{VisitID: 2, Date: "2026-06-01"}, {VisitID: 1, Date: "2020-01-01"}}})
	if *st.DueDate != "2026-07-01" || *st.RemainingDays != 16 || st.RemainingKm != nil {
		t.Errorf("%+v", st)
	}
}

func TestTires(t *testing.T) {
	std := Interval{Months: i64(6), Active: true}
	cases := []struct {
		date, season, due string
		iv                Interval
	}{
		{"2026-04-04", SeasonWinter, "2026-04-05", std}, // Ostern 2026
		{"2026-04-05", SeasonWinter, "2027-03-28", std}, // an Ostern montiert → nächstes Jahr
		{"2026-09-30", SeasonSummer, "2026-10-01", std},
		{"2026-10-01", SeasonSummer, "2027-10-01", std},
		{"2026-04-01", SeasonAllSeason, "", std},
		{"2026-04-01", "", "2026-10-01", std},
		{"2026-01-10", SeasonWinter, "2026-04-10", Interval{Months: i64(3), Custom: true, Active: true}},
	}
	for _, c := range cases {
		st := Evaluate(Evaluation{Key: KeyTireChange, Interval: c.iv, Today: "2026-01-01",
			Records: []Record{{Date: c.date, MileageKm: f64(1000), TireSeason: c.season}}})
		got := ""
		if st.DueDate != nil {
			got = *st.DueDate
		}
		if got != c.due || st.DueKm != nil {
			t.Errorf("%s %s: %q km %v, erwartet %q", c.date, c.season, got, st.DueKm, c.due)
		}
	}
}

func TestAssumedModes(t *testing.T) {
	car := CarFacts{MileageKm: f64(80000), PurchaseDate: str("2025-01-31"), OdoUnit: "km"}
	iv := Interval{Km: i64(10000), Months: i64(13), Active: true}
	eval := func(mode, key string, iv Interval, c CarFacts, pts ...Point) Status {
		return Evaluate(Evaluation{Car: c, Key: key, Interval: iv, Mode: mode, Points: pts, Today: today})
	}
	if s := eval(ModeNone, "x", iv, car); s.Status != StatusNone || s.Assumed != "" {
		t.Errorf("none: %+v", s)
	}
	if s := eval(ModeDue, "x", iv, car); s.Status != StatusOverdue || s.Assumed != ModeDue || s.DueDate != nil {
		t.Errorf("due: %+v", s)
	}
	if s := eval(ModeDue, "x", Interval{Active: true}, car); s.Status != StatusNone {
		t.Errorf("due ohne Intervall: %+v", s)
	}
	if s := eval(ModeDue, "x", Interval{Km: i64(1)}, car); s.Status != StatusNone {
		t.Errorf("deaktiviert: %+v", s)
	}
	s := eval(ModePurchase, "x", iv, car)
	// 31.01.2025 + 13 Monate = 28.02.2026 (Monatsende) und damit überfällig
	if s.Status != StatusOverdue || s.Assumed != ModePurchase || *s.DueDate != "2026-02-28" || *s.DueKm != 90000 {
		t.Errorf("purchase: %+v", s)
	}
	if want := "Kein Eintrag, ab Kauf am 31.01.2025 bei 80.000 km gerechnet"; s.Note != want {
		t.Errorf("Notiz: %q", s.Note)
	}
	// ohne Kaufdaten: ältester Eintrag und kleinster km-Stand
	s = eval(ModePurchase, "x", iv, CarFacts{}, Point{"2026-03-01", f64(2000)}, Point{"2026-05-01", f64(1500)})
	if *s.DueDate != "2027-04-01" || *s.DueKm != 11500 || s.Status != StatusOK {
		t.Errorf("geschätzt: %+v", s)
	}
	s = eval(ModePurchase, KeyTireChange, Interval{Months: i64(6), Active: true}, car)
	if *s.DueDate != "2025-04-20" || s.DueKm != nil || s.Status != StatusOverdue {
		t.Errorf("Reifen: %+v", s)
	}
}

func TestDefaultsAndSettings(t *testing.T) {
	ev := CarFacts{Fuel: "Elektro", Transmission: "Automatik"}
	diesel := CarFacts{Fuel: "Diesel", Transmission: "Manuell"}
	for _, c := range []struct {
		car  CarFacts
		key  string
		want bool
	}{
		{ev, KeyOilChange, false}, {ev, "air_filter", false}, {ev, "cabin_filter", true}, {ev, "brake_fluid", true},
		{diesel, "glow_plugs", true}, {diesel, "spark_plugs", false}, {diesel, KeyOilChange, true},
		{ev, "timing_belt", false}, {diesel, "brake_pads", false}, {diesel, "brake_pads_front", true}, {diesel, "brake_pads_rear", true},
		{diesel, "drum_brakes_rear", false},
		{CarFacts{Recorded: map[string]bool{"brake_pads": true}}, "brake_pads_front", false},
		{CarFacts{Recorded: map[string]bool{"drum_brakes_rear": true}}, "brake_pads_front", true},
		{CarFacts{Recorded: map[string]bool{"drum_brakes_rear": true}}, "brake_pads_rear", false},
		{CarFacts{Recorded: map[string]bool{"drum_brakes_front": true}}, "brake_pads_front", false},
		{CarFacts{Recorded: map[string]bool{"drum_brakes_front": true}}, "brake_pads_rear", true},
		{diesel, "coolant", false}, {diesel, KeyOther, false},
	} {
		if got := Tracked(c.car, c.key, nil, false); got != c.want {
			t.Errorf("%s %s: %v", c.car.Fuel, c.key, got)
		}
	}
	if Applicable("Diesel", "Manuell", "automatic_transmission_fluid") || !Applicable("Benzin", "CVT", "automatic_transmission_fluid") {
		t.Error("Getriebeöl")
	}
	off := &Setting{Tracked: boolp(false)}
	if Tracked(ev, KeyOilChange, off, true) || !Tracked(ev, KeyOilChange, nil, true) || Tracked(diesel, KeyOilChange, off, false) || Tracked(ev, KeyOther, nil, true) {
		t.Error("Auswahl")
	}
	if iv := EffectiveInterval(i64(1), i64(2), &Setting{IntervalCustom: true, IntervalMonths: i64(5), Active: true}); iv.Km != nil || *iv.Months != 5 || !iv.Custom {
		t.Errorf("eigenes Intervall: %+v", iv)
	}
	if iv := EffectiveInterval(i64(1), i64(2), &Setting{Active: false}); *iv.Km != 1 || iv.Custom || iv.Active {
		t.Errorf("Standard: %+v", iv)
	}
	if Mode(CarFacts{UnrecordedDefault: ModeDue}, nil) != ModeDue || Mode(CarFacts{}, &Setting{Unrecorded: str(ModePurchase)}) != ModePurchase {
		t.Error("Modus")
	}
}

func TestDates(t *testing.T) {
	for in, want := range map[int]string{2024: "2024-03-31", 2025: "2025-04-20", 2027: "2027-03-28"} {
		if got := easter(in); got != want {
			t.Errorf("Ostern %d: %s", in, got)
		}
	}
	if addMonths("2024-01-31", 1) != "2024-02-29" || addMonths("2026-11-30", 3) != "2027-02-28" || addMonths("2026-05-15", 12) != "2027-05-15" {
		t.Error("addMonths")
	}
	if m := CurrentMileage(CarFacts{MileageKm: f64(10)}, []Point{{"", f64(30)}, {"", nil}, {"", f64(20)}}); m != 30 {
		t.Errorf("km-Stand %v", m)
	}
}
