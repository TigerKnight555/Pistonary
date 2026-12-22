package fuel

import (
	"math"
	"testing"
)

func ref(id int64, date string, liters float64, cents int64, km float64, opts ...func(*Refueling)) Refueling {
	r := Refueling{ID: id, CarID: 1, Input: Input{Date: date, Liters: liters, PriceCents: cents, MileageKm: km}}
	for _, o := range opts {
		o(&r)
	}
	return r
}

func partial(r *Refueling) { r.Partial = true }
func missed(r *Refueling)  { r.Missed = true }
func station(s string) func(*Refueling) {
	return func(r *Refueling) { r.Station = s }
}

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("%s: %v, erwartet %v", name, got, want)
	}
}

func TestSegmentsFullToFull(t *testing.T) {
	segs := Segments([]Refueling{
		ref(1, "2026-01-01", 40, 6000, 1000),
		ref(2, "2026-01-10", 30, 4500, 1500),
		ref(3, "2026-01-20", 35, 5250, 2000),
	})
	if len(segs) != 2 {
		t.Fatalf("Segmente: %+v", segs)
	}
	near(t, "dist", segs[0].DistKm, 500)
	near(t, "cons", segs[0].Cons(), 6)
	near(t, "cost", segs[0].CostPer100(), 9) // 4500 ct / 500 km = 9 € je 100 km
	if segs[0].RefuelingID != 2 || segs[0].From != "2026-01-01" || segs[1].RefuelingID != 3 {
		t.Fatalf("Zuordnung: %+v", segs)
	}
}

func TestSegmentsSortsInput(t *testing.T) {
	segs := Segments([]Refueling{
		ref(3, "2026-01-20", 35, 5250, 2000),
		ref(1, "2026-01-01", 40, 6000, 1000),
		ref(2, "2026-01-10", 30, 4500, 1500),
	})
	if len(segs) != 2 || segs[0].RefuelingID != 2 {
		t.Fatalf("unsortiert: %+v", segs)
	}
}

func TestSegmentsPartialAddedToNextFull(t *testing.T) {
	segs := Segments([]Refueling{
		ref(1, "2026-01-01", 40, 6000, 1000),
		ref(2, "2026-01-05", 10, 1500, 1200, partial),
		ref(3, "2026-01-10", 30, 4500, 1500),
	})
	if len(segs) != 1 {
		t.Fatalf("Segmente: %+v", segs)
	}
	s := segs[0]
	near(t, "liters", s.Liters, 40)
	if s.PriceCents != 6000 || s.Partials != 1 || s.RefuelingID != 3 {
		t.Fatalf("Segment: %+v", s)
	}
	near(t, "dist", s.DistKm, 500)
}

func TestSegmentsLeadingPartialIgnored(t *testing.T) {
	segs := Segments([]Refueling{
		ref(1, "2026-01-01", 10, 1500, 900, partial),
		ref(2, "2026-01-02", 40, 6000, 1000),
		ref(3, "2026-01-10", 30, 4500, 1500),
	})
	if len(segs) != 1 || segs[0].Partials != 0 {
		t.Fatalf("Segmente: %+v", segs)
	}
}

func TestSegmentsMissedRestarts(t *testing.T) {
	segs := Segments([]Refueling{
		ref(1, "2026-01-01", 40, 6000, 1000),
		ref(2, "2026-01-10", 30, 4500, 2500, missed), // Tankung davor fehlt: keine Strecke 1000..2500
		ref(3, "2026-01-20", 35, 5250, 3000),
	})
	if len(segs) != 1 || segs[0].RefuelingID != 3 || segs[0].From != "2026-01-10" {
		t.Fatalf("Segmente: %+v", segs)
	}
	near(t, "dist", segs[0].DistKm, 500)
	near(t, "liters", segs[0].Liters, 35)
}

func TestSegmentsMissedPartialResetsBaseline(t *testing.T) {
	segs := Segments([]Refueling{
		ref(1, "2026-01-01", 40, 6000, 1000),
		ref(2, "2026-01-10", 10, 1500, 2500, missed, partial),
		ref(3, "2026-01-20", 35, 5250, 3000), // keine Basis: kein Segment
		ref(4, "2026-01-30", 30, 4500, 3500),
	})
	if len(segs) != 1 || segs[0].RefuelingID != 4 {
		t.Fatalf("Segmente: %+v", segs)
	}
}

func TestSegmentsIgnoreNoDistance(t *testing.T) {
	segs := Segments([]Refueling{
		ref(1, "2026-01-01", 40, 6000, 1000),
		ref(2, "2026-01-02", 30, 4500, 1000),
	})
	if len(segs) != 0 {
		t.Fatalf("Segmente: %+v", segs)
	}
}

func TestAverages(t *testing.T) {
	if AvgConsumption(nil) != nil || AvgCostPer100(nil) != nil {
		t.Fatal("ohne Segmente muss nil kommen")
	}
	segs := Segments([]Refueling{
		ref(1, "2026-01-01", 40, 6000, 1000),
		ref(2, "2026-01-10", 30, 4500, 1500),
		ref(3, "2026-01-20", 40, 7000, 2000),
	})
	near(t, "cons", *AvgConsumption(segs), 70.0/1000*100)
	near(t, "cost", *AvgCostPer100(segs), 115.0/1000*100)
}

// series baut n Volltankungen mit je 500 km und Verbrauch cons[i].
func series(cons ...float64) []Refueling {
	rs := []Refueling{ref(1, "2026-01-01", 40, 6000, 1000)}
	for i, c := range cons {
		d := "2026-" + []string{"02", "03", "04", "05", "06", "07", "08"}[i] + "-01"
		rs = append(rs, ref(int64(i+2), d, c*5, int64(c*5*150), 1000+float64(i+1)*500))
	}
	return rs
}

func TestPlausibilityOdd(t *testing.T) {
	// 5 Segmente, Median 6; 9 weicht um 50 % ab.
	pts, _, _ := Points(series(6, 6, 9, 6, 6), "cons", "all", "2026-09-01")
	if len(pts) != 5 {
		t.Fatalf("Punkte: %+v", pts)
	}
	for i, p := range pts {
		if want := i == 2; p.Odd != want {
			t.Fatalf("Punkt %d odd=%v", i, p.Odd)
		}
	}
}

func TestPlausibilityNeedsFourSegments(t *testing.T) {
	pts, _, _ := Points(series(6, 9, 6), "cons", "all", "2026-09-01")
	for _, p := range pts {
		if p.Odd {
			t.Fatalf("weniger als 4 Segmente dürfen nicht auffallen: %+v", pts)
		}
	}
}

func TestPointsRanges(t *testing.T) {
	rs := []Refueling{
		ref(1, "2025-06-15", 40, 6000, 1000),
		ref(2, "2025-12-31", 40, 6000, 2000),
		ref(3, "2026-01-01", 40, 6000, 3000),
		ref(4, "2026-02-15", 40, 6000, 4000),
		ref(5, "2026-03-15", 40, 6000, 5000),
	}
	cases := map[string]int{"month": 2, "ytd": 3, "year": 5, "all": 5}
	for rng, want := range cases {
		pts, _, _ := Points(rs, "amount", rng, "2026-03-15")
		if len(pts) != want {
			t.Errorf("range %s: %d Punkte, erwartet %d", rng, len(pts), want)
		}
	}
}

func TestPointsMonthInclusive(t *testing.T) {
	rs := []Refueling{ref(1, "2026-02-15", 40, 6000, 1000), ref(2, "2026-03-14", 40, 6000, 2000)}
	pts, _, _ := Points(rs, "amount", "month", "2026-03-15")
	if len(pts) != 2 {
		t.Fatalf("Punkte: %+v", pts)
	}
	pts, _, _ = Points(rs, "amount", "month", "2026-03-16")
	if len(pts) != 1 {
		t.Fatalf("Punkte: %+v", pts)
	}
}

func TestPointsValuesAndAvg(t *testing.T) {
	rs := []Refueling{
		ref(1, "2026-01-01", 40, 6000, 1000),
		ref(2, "2026-01-10", 20, 3000, 1400, partial),
	}
	cases := []struct {
		view      string
		first, av float64
	}{
		{"ppl", 1.5, 1.5},
		{"mileage", 1000, 0},
		{"price", 60, 45},
		{"amount", 40, 30},
	}
	for _, c := range cases {
		pts, avg, label := Points(rs, c.view, "all", "2026-02-01")
		if len(pts) != 2 {
			t.Fatalf("%s: %+v", c.view, pts)
		}
		near(t, c.view+" first", pts[0].Value, c.first)
		if c.view == "mileage" {
			if avg != nil || label == "" {
				t.Fatalf("mileage braucht Label statt Avg: %v %q", avg, label)
			}
			continue
		}
		near(t, c.view+" avg", *avg, c.av)
		if pts[0].PartialCount != 0 || pts[1].PartialCount != 1 {
			t.Fatalf("%s partialCount: %+v", c.view, pts)
		}
	}
}

func TestMileageAvgLabel(t *testing.T) {
	// 30 Tage, 1000 km -> 33,33 km/Tag -> 1.014 km/Monat
	_, _, label := Points([]Refueling{
		ref(1, "2026-01-01", 40, 6000, 1000),
		ref(2, "2026-01-31", 40, 6000, 2000),
	}, "mileage", "all", "2026-02-01")
	if label != "Ø 1.015 km/Monat" {
		t.Fatalf("Label: %q", label)
	}
	// 100 Tage -> Jahreswert
	_, _, label = Points([]Refueling{
		ref(1, "2026-01-01", 40, 6000, 1000),
		ref(2, "2026-04-11", 40, 6000, 3000),
	}, "mileage", "all", "2026-05-01")
	if label != "Ø 7.305 km/Jahr" {
		t.Fatalf("Label: %q", label)
	}
}

func TestStationsSortedByAvgPrice(t *testing.T) {
	st := Stations([]Refueling{
		ref(1, "2026-01-01", 40, 6000, 1000, station("Aral")), // 1,50
		ref(2, "2026-01-02", 10, 1700, 1100, station("Aral")), // gesamt 7700/50 -> 1,54
		ref(3, "2026-01-03", 50, 7000, 1200, station("Jet")),  // 1,40
		ref(4, "2026-01-04", 50, 7000, 1300),                  // ohne Station
	})
	if len(st) != 2 || st[0].Station != "Jet" || st[1].Station != "Aral" {
		t.Fatalf("Stationen: %+v", st)
	}
	if st[1].Count != 2 {
		t.Fatalf("Count: %+v", st[1])
	}
	near(t, "liters", st[1].Liters, 50)
	near(t, "ppl", st[1].AvgPricePerLiter, 1.54)
}

func TestKmPerDay(t *testing.T) {
	rs := []Refueling{
		ref(1, "2024-01-01", 40, 6000, 0), // zu alt
		ref(2, "2026-01-01", 40, 6000, 10000),
		ref(3, "2026-01-31", 40, 6000, 11500),
	}
	near(t, "kmPerDay", KmPerDay(rs, "2026-02-01"), 50)
	near(t, "zu wenig", KmPerDay(rs[:2], "2026-02-01"), 0)
	short := []Refueling{ref(1, "2026-01-01", 40, 6000, 10000), ref(2, "2026-01-30", 40, 6000, 10500)}
	near(t, "29 Tage", KmPerDay(short, "2026-02-01"), 0)
	near(t, "leer", KmPerDay(nil, "2026-02-01"), 0)
}

func TestAddMonthsClamps(t *testing.T) {
	cases := map[[2]any]string{
		{"2026-03-31", -1}:  "2026-02-28",
		{"2024-03-31", -1}:  "2024-02-29",
		{"2026-01-15", -12}: "2025-01-15",
		{"2026-01-15", -2}:  "2025-11-15",
	}
	for in, want := range cases {
		if got := addMonths(in[0].(string), in[1].(int)); got != want {
			t.Errorf("addMonths%v = %s, erwartet %s", in, got, want)
		}
	}
}

func TestComputeValidation(t *testing.T) {
	if _, err := Compute(nil, "nope", "all", "2026-01-01"); err == nil {
		t.Fatal("ungültige Ansicht")
	}
	if _, err := Compute(nil, "cons", "nope", "2026-01-01"); err == nil {
		t.Fatal("ungültiger Zeitraum")
	}
	st, err := Compute(nil, "cons", "all", "2026-01-01")
	if err != nil || st.Points == nil || st.Stations == nil || st.Consumption != nil || st.CostPer100 != nil {
		t.Fatalf("leer: %+v %v", st, err)
	}
}

func TestNormalize(t *testing.T) {
	ok := Input{Date: " 2026-01-02 ", Liters: 1, MileageKm: 0, Station: "  Aral "}
	if err := ok.Normalize(); err != nil || ok.Date != "2026-01-02" || ok.Station != "Aral" {
		t.Fatalf("gültig: %v %+v", err, ok)
	}
	bad := []Input{
		{Date: "02.01.2026", Liters: 1},
		{Date: "2026-13-01", Liters: 1},
		{Date: "2026-01-01", Liters: 0},
		{Date: "2026-01-01", Liters: 1, PriceCents: -1},
		{Date: "2026-01-01", Liters: 1, MileageKm: -1},
		{Date: "2026-01-01", Liters: math.NaN()},
	}
	for i, in := range bad {
		if err := in.Normalize(); err == nil {
			t.Errorf("Fall %d sollte ungültig sein", i)
		}
	}
}

func TestMileageAvgPerPeriodNumeric(t *testing.T) {
	st, err := Compute([]Refueling{
		ref(1, "2026-01-01", 40, 6000, 1000),
		ref(2, "2026-04-11", 40, 6000, 3000),
	}, "mileage", "all", "2026-05-01")
	if err != nil {
		t.Fatal(err)
	}
	if st.Period != "year" || st.AvgPerPeriodKm == nil {
		t.Fatalf("Stats: %+v", st)
	}
	near(t, "avgPerPeriodKm", *st.AvgPerPeriodKm, 7305)
}
