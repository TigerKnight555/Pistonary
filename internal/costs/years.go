package costs

import (
	"strconv"

	"github.com/TigerKnight555/Pistonary/internal/fuel"
	"github.com/TigerKnight555/Pistonary/internal/maint"
)

// Year sind die Kosten eines Kalenderjahres.
type Year struct {
	Year             int      `json:"year"`
	FuelCents        int64    `json:"fuelCents"`
	MaintenanceCents int64    `json:"maintenanceCents"`
	EventsCents      int64    `json:"eventsCents"`
	ExpensesCents    int64    `json:"expensesCents"`
	FixedCents       int64    `json:"fixedCents"`
	TotalCents       int64    `json:"totalCents"`
	DistanceKm       *float64 `json:"distanceKm"` // nil = unbekannt
	Liters           float64  `json:"liters"`
	Consumption      *float64 `json:"consumption"` // L/100 km, Messstrecken mit Ende in diesem Jahr
}

// History sind die km-Stände und Tankungen hinter Strecke, Menge und Verbrauch.
type History struct {
	PurchaseKm *float64
	Points     []maint.Point // alle datierten km-Stände
	Refuelings []fuel.Refueling
}

// ComputeYears teilt die Kosten auf Kalenderjahre auf, neuestes zuerst. Die
// Fixkosten zählen je Besitzmonat (wie Compute mit months = 0) und werden
// fortlaufend gerundet, damit die Jahre zusammen genau die Gesamtsumme ergeben.
func ComputeYears(in Input, h History, today string) []Year {
	since := parseDate(ownedSince(in, today))
	now := parseDate(today)
	last := now.Year()
	for _, e := range in.Entries {
		last = max(last, parseDate(e.Date).Year())
	}
	out := make([]Year, last-since.Year()+1)
	perYear := float64(yearly(in))
	months, fixedSoFar := 0, int64(0)
	for i := range out {
		y := &out[i]
		y.Year = since.Year() + i
		from, to := 1, 12
		if y.Year == since.Year() {
			from = int(since.Month())
		}
		if y.Year == now.Year() {
			to = int(now.Month())
		}
		if y.Year <= now.Year() {
			months += max(0, to-from+1)
		}
		fixed := round(perYear * float64(months) / 12)
		y.FixedCents, fixedSoFar = fixed-fixedSoFar, fixed
	}
	for _, e := range in.Entries {
		y := &out[parseDate(e.Date).Year()-since.Year()]
		switch e.Category {
		case Fuel:
			y.FuelCents += e.Cents
		case Maintenance:
			y.MaintenanceCents += e.Cents
		case Events:
			y.EventsCents += e.Cents
		case Expenses:
			y.ExpensesCents += e.Cents
		}
	}
	segments := fuel.Segments(h.Refuelings)
	for i := range out {
		y := &out[i]
		y.TotalCents = y.FuelCents + y.MaintenanceCents + y.EventsCents + y.ExpensesCents + y.FixedCents
		prefix := yearPrefix(y.Year)
		for _, r := range h.Refuelings {
			if r.Date[:4] == prefix {
				y.Liters += r.Liters
			}
		}
		var ending []fuel.Segment
		for _, s := range segments {
			if s.Date[:4] == prefix {
				ending = append(ending, s)
			}
		}
		y.Consumption = fuel.AvgConsumption(ending)
		y.DistanceKm = distance(h, prefix)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// yearPrefix ist das Jahr so, wie Daten damit beginnen (vierstellig).
func yearPrefix(y int) string {
	s := strconv.Itoa(10000 + y)
	return s[1:]
}

// distance ist der Unterschied zwischen dem letzten bekannten Stand bis Ende des
// Jahres und bis Ende des Vorjahres (ohne frühere Stände: Tachostand beim Kauf,
// sonst die erste Ablesung). nil, wenn es im Jahr keinen Stand gibt oder sich
// keine Strecke ergibt.
func distance(h History, year string) *float64 {
	var before, within []maint.Point
	var first *float64
	for _, p := range h.Points {
		if p.MileageKm == nil {
			continue
		}
		switch y := p.Date[:4]; {
		case y < year:
			before = append(before, p)
		case y == year:
			within = append(within, p)
			if first == nil || *p.MileageKm < *first {
				first = p.MileageKm
			}
		}
	}
	if len(within) == 0 {
		return nil
	}
	car := maint.CarFacts{MileageKm: h.PurchaseKm}
	var start float64
	switch {
	case len(before) > 0:
		start = maint.CurrentMileage(car, before)
	case h.PurchaseKm != nil:
		start = *h.PurchaseKm
	default:
		start = *first
	}
	km := maint.CurrentMileage(car, append(before, within...)) - start
	if km <= 0 {
		return nil
	}
	return &km
}
