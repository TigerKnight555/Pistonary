// Package costs berechnet die Gesamtkosten eines Fahrzeugs. Nichts wird gespeichert.
package costs

import (
	"math"
	"time"
)

// Periods sind die gültigen Zeiträume in Monaten; 0 = gesamt.
var Periods = []int{0, 1, 3, 6, 12}

// Category ordnet eine Ausgabe zu.
type Category int

const (
	Fuel Category = iota
	Maintenance
	Events
	Expenses
)

// Entry ist eine datierte Ausgabe.
type Entry struct {
	Category  Category
	Date      string // JJJJ-MM-TT
	Cents     int64
	MileageKm *float64 // nur Tankungen: Grundlage der gefahrenen Strecke
}

type Input struct {
	Entries        []Entry
	TaxCents       *int64 // je Jahr
	InsuranceCents *int64 // je Jahr
	PurchaseDate   *string
}

type Summary struct {
	Months           int    `json:"months"` // Monate, über die gerechnet wurde
	FuelCents        int64  `json:"fuelCents"`
	MaintenanceCents int64  `json:"maintenanceCents"`
	EventsCents      int64  `json:"eventsCents"`
	ExpensesCents    int64  `json:"expensesCents"`
	FixedCents       int64  `json:"fixedCents"`
	TotalCents       int64  `json:"totalCents"`
	PerMonthCents    int64  `json:"perMonthCents"`
	Per100KmCents    *int64 `json:"per100KmCents"` // Sprit, Wartung, Ereignisse zwischen erster und letzter Tankung; nil = Strecke unbekannt
}

// Compute summiert die Kosten der letzten months Monate (0 = alles). Steuer und
// Versicherung werden anteilig je Monat gerechnet, höchstens für die Monate seit
// Kauf bzw. erstem Eintrag; gerundet wird erst am Ende.
func Compute(in Input, months int, today string) Summary {
	start := ""
	m := monthsOwned(in, today)
	if months > 0 {
		start = addMonths(today, -months)
		m = min(months, m)
	}
	s := Summary{Months: m}
	// Zeiträume enden heute; "Gesamt" zählt auch Vorausdatiertes, damit die
	// Jahresübersicht dieselbe Summe ergibt.
	counts := func(e *Entry) bool { return months == 0 || (e.Date >= start && e.Date <= today) }
	// Strecke von der ersten zur letzten Tankung im Zeitraum (nach Datum, dann km).
	// Deren erste zählt nicht zur Strecke: ihr Sprit wurde davor verfahren.
	var first, last *Entry
	before := func(a, b *Entry) bool {
		return a.Date < b.Date || (a.Date == b.Date && *a.MileageKm < *b.MileageKm)
	}
	for i := range in.Entries {
		e := &in.Entries[i]
		if !counts(e) {
			continue
		}
		switch e.Category {
		case Fuel:
			s.FuelCents += e.Cents
		case Maintenance:
			s.MaintenanceCents += e.Cents
		case Events:
			s.EventsCents += e.Cents
		case Expenses:
			s.ExpensesCents += e.Cents
		}
		if e.MileageKm != nil {
			if first == nil || before(e, first) {
				first = e
			}
			if last == nil || before(last, e) {
				last = e
			}
		}
	}
	fixed := float64(yearly(in)) * float64(m) / 12
	total := float64(s.FuelCents+s.MaintenanceCents+s.EventsCents+s.ExpensesCents) + fixed
	s.FixedCents = round(fixed)
	s.TotalCents = round(total)
	s.PerMonthCents = round(total / float64(m))
	if first != nil {
		if km := *last.MileageKm - *first.MileageKm; km > 0 {
			// Wartung und Ereignisse nur aus der gemessenen Strecke.
			running := s.FuelCents - first.Cents
			for i := range in.Entries {
				e := &in.Entries[i]
				if (e.Category == Maintenance || e.Category == Events) && counts(e) &&
					e.Date >= first.Date && e.Date <= last.Date {
					running += e.Cents
				}
			}
			v := round(float64(running*100) / km)
			s.Per100KmCents = &v
		}
	}
	return s
}

// yearly sind die Fixkosten je Jahr.
func yearly(in Input) int64 {
	var sum int64
	for _, v := range []*int64{in.TaxCents, in.InsuranceCents} {
		if v != nil {
			sum += *v
		}
	}
	return sum
}

// monthsOwned zählt die Monate seit Kauf oder erstem Eintrag (das frühere Datum),
// ohne beides 1.
func monthsOwned(in Input, today string) int { return monthsBetween(ownedSince(in, today), today) }

func ownedSince(in Input, today string) string {
	since := today
	if in.PurchaseDate != nil && *in.PurchaseDate != "" {
		since = min(since, *in.PurchaseDate)
	}
	for _, e := range in.Entries {
		since = min(since, e.Date)
	}
	return since
}

func round(v float64) int64 { return int64(math.Round(v)) }

func parseDate(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s) // Daten sind beim Speichern geprüft
	return t
}

// monthsBetween zählt die berührten Kalendermonate von a bis b, mindestens 1.
func monthsBetween(a, b string) int {
	x, y := parseDate(a), parseDate(b)
	return max(1, (y.Year()-x.Year())*12+int(y.Month())-int(x.Month())+1)
}

// addMonths verschiebt um n Monate; ein nicht vorhandener Tag rückt auf den Monatsletzten.
func addMonths(date string, n int) string {
	t := parseDate(date)
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), last)-1).Format(time.DateOnly)
}
