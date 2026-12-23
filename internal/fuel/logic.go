package fuel

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/prefs"
)

// Gültige Werte für view und range der Statistik.
var (
	Views  = prefs.ChartViews
	Ranges = []string{"month", "ytd", "year", "all"}
)

// Segment ist eine Messstrecke von Volltankung zu Volltankung.
type Segment struct {
	RefuelingID int64   // die abschließende Volltankung
	Date        string  // Datum der abschließenden Volltankung
	From        string  // Datum der vorherigen Volltankung
	DistKm      float64 // gefahrene Strecke
	Liters      float64 // getankte Menge inkl. Teiltankungen dazwischen
	PriceCents  int64
	Partials    int // Anzahl eingerechneter Teiltankungen
}

// Cons ist der Verbrauch in L/100 km.
func (s Segment) Cons() float64 { return s.Liters / s.DistKm * 100 }

// CostPer100 sind die Kosten in € je 100 km.
func (s Segment) CostPer100() float64 { return float64(s.PriceCents) / 100 / s.DistKm * 100 }

func sorted(refs []Refueling) []Refueling {
	rs := slices.Clone(refs)
	slices.SortStableFunc(rs, func(a, b Refueling) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.MileageKm, b.MileageKm), cmp.Compare(a.ID, b.ID))
	})
	return rs
}

// Segments rechnet Volltank-zu-Volltank: Teiltankungen zählen zur nächsten
// Volltankung. Fehlt die vorherige Tankung (Missed), wird neu angesetzt statt
// eine falsche Strecke zu rechnen. Nur Strecken mit Distanz und Menge > 0 zählen.
func Segments(refs []Refueling) []Segment {
	rs := sorted(refs)
	out := []Segment{}
	last := -1
	for i, r := range rs {
		if r.Missed {
			if r.Partial {
				last = -1
			} else {
				last = i
			}
			continue
		}
		if r.Partial {
			continue
		}
		if last >= 0 {
			var l float64
			var p int64
			np := 0
			for k := last + 1; k <= i; k++ {
				l += rs[k].Liters
				p += rs[k].PriceCents
				if rs[k].Partial {
					np++
				}
			}
			if d := r.MileageKm - rs[last].MileageKm; d > 0 && l > 0 {
				out = append(out, Segment{RefuelingID: r.ID, Date: r.Date, From: rs[last].Date,
					DistKm: d, Liters: l, PriceCents: p, Partials: np})
			}
		}
		last = i
	}
	return out
}

// totals summiert Menge, Preis (Cent) und Strecke über alle Segmente.
func totals(segs []Segment) (liters float64, cents int64, km float64) {
	for _, s := range segs {
		liters += s.Liters
		cents += s.PriceCents
		km += s.DistKm
	}
	return
}

// AvgConsumption ist der Durchschnittsverbrauch in L/100 km über alle Segmente.
func AvgConsumption(segs []Segment) *float64 {
	l, _, d := totals(segs)
	if d <= 0 {
		return nil
	}
	v := l / d * 100
	return &v
}

// AvgCostPer100 sind die durchschnittlichen Kosten in € je 100 km.
func AvgCostPer100(segs []Segment) *float64 {
	_, p, d := totals(segs)
	if d <= 0 {
		return nil
	}
	v := float64(p) / 100 / d * 100
	return &v
}

type Point struct {
	Date         string  `json:"date"`
	Value        float64 `json:"value"`
	RefuelingID  int64   `json:"refuelingId"`
	Odd          bool    `json:"odd"`          // auffällig (nur cons/cost)
	PartialCount int     `json:"partialCount"` // cons/cost: eingerechnete Teiltankungen, sonst 1 bei Teiltankung
}

type Station struct {
	Station          string  `json:"station"`
	Count            int     `json:"count"`
	Liters           float64 `json:"liters"`
	AvgPricePerLiter float64 `json:"avgPricePerLiter"` // €/L
}

type Stats struct {
	Points   []Point  `json:"points"`
	Avg      *float64 `json:"avg"`
	AvgLabel string   `json:"avgLabel"`
	// Nur mileage: Zahlenwert zu AvgLabel, damit das Frontend in Meilen formatieren kann.
	AvgPerPeriodKm *float64  `json:"avgPerPeriodKm"`
	Period         string    `json:"period"`      // "month", "year" oder ""
	Consumption    *float64  `json:"consumption"` // L/100 km über alle Segmente
	CostPer100     *float64  `json:"costPer100"`  // € je 100 km über alle Segmente
	Stations       []Station `json:"stations"`
	KmPerDay       float64   `json:"kmPerDay"`
}

func ValidView(v string) bool  { return slices.Contains(Views, v) }
func ValidRange(r string) bool { return slices.Contains(Ranges, r) }

// Compute berechnet alle Statistiken. today ist JJJJ-MM-TT (in Tests injizierbar).
func Compute(refs []Refueling, view, rng, today string) (Stats, error) {
	if !ValidView(view) {
		return Stats{}, fmt.Errorf("unbekannte Ansicht %q", view)
	}
	if !ValidRange(rng) {
		return Stats{}, fmt.Errorf("unbekannter Zeitraum %q", rng)
	}
	rs := sorted(refs)
	segs := Segments(rs)
	st := Stats{
		Consumption: AvgConsumption(segs),
		CostPer100:  AvgCostPer100(segs),
		Stations:    Stations(rs),
		KmPerDay:    KmPerDay(rs, today),
	}
	st.Points, st.Avg, st.AvgLabel = Points(rs, view, rng, today)
	if view == "mileage" {
		if v, period, ok := perPeriod(st.Points); ok {
			st.AvgPerPeriodKm, st.Period = &v, period
		}
	}
	return st, nil
}

// rangeStart liefert das erste Datum des Zeitraums (inklusive).
func rangeStart(rng, today string) string {
	switch rng {
	case "month":
		return addMonths(today, -1)
	case "ytd":
		return today[:4] + "-01-01"
	case "year":
		return addMonths(today, -12)
	}
	return "0000-00-00"
}

// Points liefert die Diagrammpunkte, die Durchschnittslinie und ggf. ein
// Textlabel (nur Kilometerstand-Ansicht).
func Points(refs []Refueling, view, rng, today string) (pts []Point, avg *float64, avgLabel string) {
	rs := sorted(refs)
	start := rangeStart(rng, today)
	pts = []Point{}
	if view == "cons" || view == "cost" {
		all := Segments(rs)
		// Plausibilität: >25 % Abweichung vom Median deutet auf eine nicht
		// markierte Teiltankung oder eine vergessene Tankung hin.
		cons := make([]float64, len(all))
		for i, s := range all {
			cons[i] = s.Cons()
		}
		slices.Sort(cons)
		med := 0.0
		if len(cons) > 0 {
			med = cons[len(cons)/2]
		}
		var in []Segment
		for _, s := range all {
			if s.Date < start {
				continue
			}
			in = append(in, s)
			v := s.Cons()
			if view == "cost" {
				v = s.CostPer100()
			}
			odd := len(all) >= 4 && med > 0 && math.Abs(s.Cons()-med)/med > 0.25
			pts = append(pts, Point{Date: s.Date, Value: v, RefuelingID: s.RefuelingID, Odd: odd, PartialCount: s.Partials})
		}
		if view == "cons" {
			avg = AvgConsumption(in)
		} else {
			avg = AvgCostPer100(in)
		}
		return
	}
	var f []Refueling
	for _, r := range rs {
		if r.Date >= start {
			f = append(f, r)
		}
	}
	var sum float64
	for _, r := range f {
		var v float64
		switch view {
		case "ppl":
			v = float64(r.PriceCents) / 100 / r.Liters
		case "mileage":
			v = r.MileageKm
		case "price":
			v = float64(r.PriceCents) / 100
		default:
			v = r.Liters
		}
		pc := 0
		if r.Partial {
			pc = 1
		}
		pts = append(pts, Point{Date: r.Date, Value: v, RefuelingID: r.ID, PartialCount: pc})
		sum += v
	}
	if len(pts) > 0 {
		a := sum / float64(len(pts))
		avg = &a
	}
	if view == "mileage" {
		if v, period, ok := perPeriod(pts); ok {
			avg = nil
			unit := " km/Jahr"
			if period == "month" {
				unit = " km/Monat"
			}
			avgLabel = "Ø " + formatInt(v) + unit
		}
	}
	return
}

// perPeriod ist die Fahrleistung in km je Monat (bis 62 Tage Spanne) oder je Jahr,
// aus den Punkten der Kilometerstand-Ansicht.
func perPeriod(pts []Point) (v float64, period string, ok bool) {
	if len(pts) < 2 {
		return 0, "", false
	}
	first, last := pts[0], pts[len(pts)-1]
	dd := math.Max(1, float64(daysBetween(first.Date, last.Date)))
	perDay := (last.Value - first.Value) / dd
	if dd <= 62 {
		return perDay * 30.44, "month", true
	}
	return perDay * 365.25, "year", true
}

// Stations vergleicht Tankstellen nach durchschnittlichem Literpreis (günstigste zuerst).
func Stations(refs []Refueling) []Station {
	type acc struct {
		n     int
		l     float64
		cents int64
	}
	by := map[string]*acc{}
	for _, r := range refs {
		if r.Station == "" {
			continue
		}
		a := by[r.Station]
		if a == nil {
			a = &acc{}
			by[r.Station] = a
		}
		a.n++
		a.l += r.Liters
		a.cents += r.PriceCents
	}
	out := []Station{}
	for s, a := range by {
		out = append(out, Station{Station: s, Count: a.n, Liters: a.l, AvgPricePerLiter: float64(a.cents) / 100 / a.l})
	}
	slices.SortFunc(out, func(a, b Station) int {
		return cmp.Or(cmp.Compare(a.AvgPricePerLiter, b.AvgPricePerLiter), strings.Compare(a.Station, b.Station))
	})
	return out
}

// minKmPerDaySpan: kürzere Zeiträume sagen nichts über die Fahrleistung aus.
const minKmPerDaySpan = 30

// KmPerDay ist die mittlere Tagesstrecke über die Tankungen der letzten 12 Monate;
// 0 = unbekannt (Tankungen über weniger als 30 Tage).
func KmPerDay(refs []Refueling, today string) float64 {
	start := addMonths(today, -12)
	var f []Refueling
	for _, r := range sorted(refs) {
		if r.Date >= start {
			f = append(f, r)
		}
	}
	if len(f) < 2 {
		return 0
	}
	d := daysBetween(f[0].Date, f[len(f)-1].Date)
	if d < minKmPerDaySpan {
		return 0
	}
	return (f[len(f)-1].MileageKm - f[0].MileageKm) / float64(d)
}

func parseDate(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	return t
}

func daysBetween(a, b string) int {
	return int(math.Round(parseDate(b).Sub(parseDate(a)).Hours() / 24))
}

// addMonths verschiebt um n Monate; ein nicht vorhandener Tag rückt auf den Monatsletzten.
func addMonths(date string, n int) string {
	t := parseDate(date)
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(d, last), 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

// formatInt formatiert gerundet mit Punkt als Tausendertrenner (deutsch).
func formatInt(v float64) string {
	n := int64(math.Round(v))
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprint(n)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
