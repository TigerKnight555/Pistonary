package maint

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/prefs"
)

// Thresholds sind die Schwellen für den Status "soon" (Einstellung des Benutzers).
type Thresholds struct{ Days, Km int }

var defaultThresholds = Thresholds{prefs.DefaultSoonDays, prefs.DefaultSoonKm}

const (
	StatusOK      = "ok"
	StatusSoon    = "soon"
	StatusOverdue = "overdue"
	StatusNone    = "none"

	ModePurchase = "purchase"
	ModeDue      = "due"
	ModeNone     = "none"

	SeasonSummer    = "summer"
	SeasonWinter    = "winter"
	SeasonAllSeason = "allseason"

	KeyOther      = "other"
	KeyOilChange  = "oil_change"
	KeyTireChange = "tire_change"

	KeyTireReplacement = "tire_replacement"

	// Sammelarten von früher, nur noch für vorhandene Einträge.
	keyBrakePads  = "brake_pads"
	keyBrakeDiscs = "brake_discs"

	keyPadsFront  = "brake_pads_front"
	keyPadsRear   = "brake_pads_rear"
	keyDrumsFront = "drum_brakes_front"
	keyDrumsRear  = "drum_brakes_rear"
)

// defaultKeys sind die ab Werk überwachten Arten (sofern zum Fahrzeug passend).
var defaultKeys = []string{KeyOilChange, "air_filter", "cabin_filter", "spark_plugs", "glow_plugs",
	keyPadsFront, keyPadsRear, "brake_fluid", KeyTireChange, "battery", "inspection"}

// CarFacts sind die für die Berechnung nötigen Fahrzeugdaten.
type CarFacts struct {
	Fuel, Transmission string
	MileageKm          *float64 // Tachostand beim Kauf
	OdoUnit            string
	PurchaseDate       *string
	UnrecordedDefault  string
	Recorded           map[string]bool // Schlüssel der Standardarten mit Einträgen
}

// Point ist ein datierter km-Stand (Tankung oder Werkstatttermin).
type Point struct {
	Date      string
	MileageKm *float64
}

// Record ist eine durchgeführte Wartung einer Art.
type Record struct {
	VisitID    int64
	Date       string
	MileageKm  *float64
	TireSeason string
	DueDate    *string // manuell festgelegte Fälligkeit
	DueKm      *float64
}

// Setting ist die Einstellung einer Art für ein Fahrzeug.
type Setting struct {
	Tracked        *bool // nil = Standardauswahl
	IntervalCustom bool
	IntervalKm     *int64
	IntervalMonths *int64
	Active         bool
	Unrecorded     *string // nil = Fahrzeug-Standard
}

type Interval struct {
	Km     *int64 `json:"km"`
	Months *int64 `json:"months"`
	Custom bool   `json:"custom"`
	Active bool   `json:"active"`
}

// Status ist die berechnete Fälligkeit einer Art.
type Status struct {
	Status        string   `json:"status"`
	DueDate       *string  `json:"dueDate"`
	DueKm         *float64 `json:"dueKm"`
	RemainingDays *int     `json:"remainingDays"`
	RemainingKm   *float64 `json:"remainingKm"`
	Note          string   `json:"note"`
	Assumed       string   `json:"assumed"` // "purchase", "due" oder ""
	Manual        bool     `json:"manual"`
}

// Applicable meldet, ob eine Art zu Kraftstoff und Getriebe passt.
func Applicable(fuel, transmission, key string) bool {
	f, t := strings.ToLower(fuel), strings.ToLower(transmission)
	has := func(s string, parts ...string) bool {
		return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(s, p) })
	}
	switch {
	case has(f, "elektro") && slices.Contains([]string{KeyOilChange, "spark_plugs", "glow_plugs", "air_filter",
		"fuel_filter", "timing_belt", "drive_belt", "automatic_transmission_fluid", "manual_transmission_fluid"}, key):
		return false
	case key == keyBrakePads || key == keyBrakeDiscs:
		return false
	case key == "glow_plugs":
		return has(f, "diesel")
	case key == "spark_plugs":
		return has(f, "benzin", "hybrid", "erdgas")
	case key == "manual_transmission_fluid":
		return !has(t, "automatik")
	case key == "automatic_transmission_fluid":
		return has(t, "automatik", "cvt", "doppel")
	}
	return true
}

// Tracked: eigene Auswahl, sonst alles mit Einträgen (außer "Sonstiges") und die
// Standardauswahl.
func Tracked(c CarFacts, key string, s *Setting, hasRecords bool) bool {
	if s != nil && s.Tracked != nil {
		return *s.Tracked
	}
	if hasRecords && key != KeyOther {
		return true
	}
	switch {
	case (key == keyPadsFront || key == keyPadsRear) && c.Recorded[keyBrakePads]:
		return false // die Sammelart zählt, bis ihre Einträge zugeordnet sind
	case key == keyPadsFront && c.Recorded[keyDrumsFront], key == keyPadsRear && c.Recorded[keyDrumsRear]:
		return false
	}
	return slices.Contains(defaultKeys, key) && Applicable(c.Fuel, c.Transmission, key)
}

// EffectiveInterval liefert das für das Fahrzeug gültige Intervall.
func EffectiveInterval(defKm, defMonths *int64, s *Setting) Interval {
	iv := Interval{Km: defKm, Months: defMonths, Active: true}
	if s == nil {
		return iv
	}
	iv.Active = s.Active
	if s.IntervalCustom {
		iv.Km, iv.Months, iv.Custom = s.IntervalKm, s.IntervalMonths, true
	}
	return iv
}

// Mode liefert die wirksame Annahme für eine Art ohne Eintrag.
func Mode(c CarFacts, s *Setting) string {
	if s != nil && s.Unrecorded != nil {
		return *s.Unrecorded
	}
	if c.UnrecordedDefault == "" {
		return ModeNone
	}
	return c.UnrecordedDefault
}

// CurrentMileage ist der höchste bekannte km-Stand.
func CurrentMileage(c CarFacts, points []Point) float64 {
	var m float64
	if c.MileageKm != nil {
		m = *c.MileageKm
	}
	for _, p := range points {
		if p.MileageKm != nil {
			m = max(m, *p.MileageKm)
		}
	}
	return m
}

// purchaseBase: Kaufdatum (sonst ältester Eintrag, sonst heute) und km beim Kauf
// (sonst kleinster bekannter Stand). guessed = kein Kaufdatum hinterlegt.
func purchaseBase(c CarFacts, points []Point, today string) (date string, km *float64, guessed bool) {
	first := ""
	var low *float64
	for _, p := range points {
		if first == "" || p.Date < first {
			first = p.Date
		}
		if p.MileageKm != nil && (low == nil || *p.MileageKm < *low) {
			low = p.MileageKm
		}
	}
	km = low
	if c.MileageKm != nil {
		km = c.MileageKm
	}
	switch {
	case c.PurchaseDate != nil && *c.PurchaseDate != "":
		return *c.PurchaseDate, km, false
	case first != "":
		return first, km, true
	}
	return today, km, true
}

// latest liefert den jüngsten Eintrag (Datum, dann km, dann Termin-ID).
func latest(records []Record) *Record {
	if len(records) == 0 {
		return nil
	}
	km := func(r Record) float64 {
		if r.MileageKm == nil {
			return 0
		}
		return *r.MileageKm
	}
	r := slices.MaxFunc(records, func(a, b Record) int {
		if c := strings.Compare(a.Date, b.Date); c != 0 {
			return c
		}
		if d := km(a) - km(b); d != 0 {
			return int(math.Copysign(1, d))
		}
		return int(a.VisitID - b.VisitID)
	})
	return &r
}

// Evaluation sind die Eingaben der Statusberechnung einer Art.
type Evaluation struct {
	Soon     *Thresholds // nil = Standardwerte
	Car      CarFacts
	Key      string
	Interval Interval
	Mode     string
	Records  []Record // nur diese Art
	Points   []Point  // alle km-Stände des Fahrzeugs
	Today    string   // JJJJ-MM-TT
}

// Evaluate berechnet Status und Fälligkeit.
func Evaluate(e Evaluation) Status {
	cur := CurrentMileage(e.Car, e.Points)
	last := latest(e.Records)
	if last == nil {
		return assumedStatus(e, cur)
	}
	iv := e.Interval
	if !iv.Active {
		return Status{Status: StatusOK, Note: "Für dieses Fahrzeug deaktiviert"}
	}
	st := Status{DueDate: dueDateAfter(last.Date, iv.Months)}
	if iv.Km != nil && last.MileageKm != nil {
		v := *last.MileageKm + float64(*iv.Km)
		st.DueKm = &v
	}
	// Reifenwechsel nach O-bis-O: Winterreifen bis Ostern, Sommerreifen bis Oktober.
	if e.Key == KeyTireChange && !iv.Custom {
		st.DueKm = nil
		switch last.TireSeason {
		case SeasonWinter:
			d := nextEaster(last.Date)
			st.DueDate, st.Note = &d, "Winterreifen montiert, Wechsel ab Ostern"
		case SeasonSummer:
			d := nextOctober(last.Date)
			st.DueDate, st.Note = &d, "Sommerreifen montiert, Wechsel ab Oktober"
		case SeasonAllSeason:
			st.DueDate, st.Note = nil, "Allwetterreifen montiert, kein Wechsel nötig"
		}
	}
	if last.DueDate != nil {
		st.DueDate, st.Manual = last.DueDate, true
	}
	if last.DueKm != nil {
		st.DueKm, st.Manual = last.DueKm, true
	}
	return finish(st, cur, e.Today, e.Soon)
}

// assumedStatus bewertet eine Art ohne Eintrag, z. B. nach dem Autokauf.
func assumedStatus(e Evaluation, cur float64) Status {
	iv := e.Interval
	noInterval := iv.Km == nil && iv.Months == nil && (e.Key != KeyTireChange || iv.Custom)
	if e.Mode == ModeNone || e.Mode == "" || !iv.Active || noInterval {
		return Status{Status: StatusNone}
	}
	if e.Mode == ModeDue {
		return Status{Status: StatusOverdue, Assumed: ModeDue, Note: "Kein Eintrag, als sofort fällig angenommen"}
	}
	date, km, guessed := purchaseBase(e.Car, e.Points, e.Today)
	st := Status{Assumed: ModePurchase, DueDate: dueDateAfter(date, iv.Months)}
	if iv.Km != nil && km != nil {
		v := *km + float64(*iv.Km)
		st.DueKm = &v
	}
	if e.Key == KeyTireChange && !iv.Custom {
		d := min(nextEaster(date), nextOctober(date))
		st.DueDate, st.DueKm = &d, nil
	}
	note := "Kein Eintrag, ab Kauf "
	if guessed {
		note += "(erster Eintrag) "
	}
	note += "am " + germanDate(date)
	if km != nil {
		note += " bei " + distance(*km, e.Car.OdoUnit)
	}
	st.Note = note + " gerechnet"
	return finish(st, cur, e.Today, e.Soon)
}

// finish setzt Status und Restwerte aus der Fälligkeit.
func finish(st Status, cur float64, today string, t *Thresholds) Status {
	if t == nil {
		t = &defaultThresholds
	}
	soon := addDays(today, t.Days)
	switch {
	case (st.DueDate != nil && *st.DueDate <= today) || (st.DueKm != nil && cur >= *st.DueKm):
		st.Status = StatusOverdue
	case (st.DueDate != nil && *st.DueDate <= soon) || (st.DueKm != nil && cur >= *st.DueKm-float64(t.Km)):
		st.Status = StatusSoon
	default:
		st.Status = StatusOK
	}
	if st.DueDate != nil {
		d := int(math.Round(parseDate(*st.DueDate).Sub(parseDate(today)).Hours() / 24))
		st.RemainingDays = &d
	}
	if st.DueKm != nil {
		v := *st.DueKm - cur
		st.RemainingKm = &v
	}
	return st
}

func parseDate(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s) // Daten sind beim Speichern geprüft
	return t
}

func addDays(s string, n int) string { return parseDate(s).AddDate(0, 0, n).Format(time.DateOnly) }

// addMonths addiert Monate und klemmt auf das Monatsende (31.01. + 1 = 28.02.).
func addMonths(s string, months int) string {
	t := parseDate(s)
	first := time.Date(t.Year(), t.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), last)-1).Format(time.DateOnly)
}

func dueDateAfter(date string, months *int64) *string {
	if months == nil {
		return nil
	}
	d := addMonths(date, int(*months))
	return &d
}

// easter liefert den Ostersonntag (Gaußsche Osterformel, gregorianisch).
func easter(y int) string {
	a, b, c := y%19, y/100, y%100
	d, e := b/4, b%4
	g := (b - (b+8)/25 + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	day := (h+l-7*m+114)%31 + 1
	return fmt.Sprintf("%04d-%02d-%02d", y, month, day)
}

func nextEaster(s string) string {
	y := parseDate(s).Year()
	if e := easter(y); e > s {
		return e
	}
	return easter(y + 1)
}

func nextOctober(s string) string {
	y := parseDate(s).Year()
	if d := fmt.Sprintf("%04d-10-01", y); d > s {
		return d
	}
	return fmt.Sprintf("%04d-10-01", y+1)
}

func germanDate(iso string) string { return parseDate(iso).Format("02.01.2006") }

// distance formatiert einen km-Wert in der Tacho-Einheit mit Tausenderpunkten.
func distance(km float64, unit string) string {
	if unit == "mi" {
		km /= 1.609344
	} else {
		unit = "km"
	}
	s := fmt.Sprintf("%d", int64(math.Round(km)))
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s + " " + unit
}
