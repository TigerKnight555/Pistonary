package costs

import (
	"math"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/fuel"
	"github.com/TigerKnight555/Pistonary/internal/maint"
)

func refueling(date string, km, liters float64) fuel.Refueling {
	return fuel.Refueling{Input: fuel.Input{Date: date, MileageKm: km, Liters: liters}}
}

func TestEventsAndExpenses(t *testing.T) {
	km := func(v float64) *float64 { return &v }
	got := Compute(Input{Entries: []Entry{
		{Category: Fuel, Date: "2026-12-01", Cents: 1000, MileageKm: km(0)},
		{Category: Fuel, Date: "2026-12-02", Cents: 2000, MileageKm: km(1000)},
		{Category: Events, Date: "2026-11-03", Cents: 500},
		{Category: Expenses, Date: "2026-10-03", Cents: 9000},
	}}, 0, "2026-12-22")
	if got.Months != 3 || got.EventsCents != 500 || got.ExpensesCents != 9000 || got.TotalCents != 12500 || got.PerMonthCents != 4167 {
		t.Errorf("%+v", got)
	}
	// 2000 Sprit ohne erste Tankung / 1000 km; das Ereignis liegt vor der ersten
	// Tankung, sonstige Kosten zählen nie.
	if got.Per100KmCents == nil || *got.Per100KmCents != 200 {
		t.Errorf("je 100 km: %v", got.Per100KmCents)
	}
}

func TestComputeYears(t *testing.T) {
	tax, insurance := int64(10000), int64(20001)
	purchase, start := "2024-11-15", 1000.0
	in := Input{TaxCents: &tax, InsuranceCents: &insurance, PurchaseDate: &purchase, Entries: []Entry{
		{Category: Fuel, Date: "2024-12-01", Cents: 5000},
		{Category: Fuel, Date: "2025-01-05", Cents: 6000},
		{Category: Maintenance, Date: "2025-03-01", Cents: 700},
		{Category: Events, Date: "2026-02-01", Cents: 800},
		{Category: Expenses, Date: "2026-03-01", Cents: 900},
	}}
	km := func(v float64) *float64 { return &v }
	refs := []fuel.Refueling{refueling("2024-12-01", 1500, 40), refueling("2025-01-05", 2000, 35)}
	h := History{PurchaseKm: &start, Refuelings: refs, Points: []maint.Point{
		{Date: "2024-12-01", MileageKm: km(1500)}, {Date: "2025-01-05", MileageKm: km(2000)},
		{Date: "2025-03-01"}, {Date: "2026-02-01", MileageKm: km(9000)},
	}}
	years := ComputeYears(in, h, "2026-12-22")
	if len(years) != 3 || years[0].Year != 2026 || years[2].Year != 2024 {
		t.Fatalf("Jahre: %+v", years)
	}
	var sum int64
	for _, y := range years {
		sum += y.TotalCents
	}
	if total := Compute(in, 0, "2026-12-22").TotalCents; sum != total {
		t.Errorf("Summe der Jahre %d, gesamt %d", sum, total)
	}
	// Kaufjahr: 2 Monate, Folgejahr 12, laufendes Jahr 12 (bis Dezember).
	if years[2].FixedCents != 5000 || years[1].FixedCents != 30001 || years[0].FixedCents != 30001 {
		t.Errorf("Fixkosten: %d %d %d", years[2].FixedCents, years[1].FixedCents, years[0].FixedCents)
	}
	for i, want := range []float64{7000, 500, 500} {
		if d := years[i].DistanceKm; d == nil || *d != want {
			t.Errorf("Strecke %d: %v", years[i].Year, d)
		}
	}
	// Messstrecke 2024→2025 endet 2025: 35 L auf 500 km.
	if c := years[1].Consumption; c == nil || math.Abs(*c-7) > 1e-9 || years[2].Consumption != nil || years[2].Liters != 40 {
		t.Errorf("Verbrauch: %v %+v", c, years[2])
	}
}

func TestComputeYearsUnknownDistance(t *testing.T) {
	km := func(v float64) *float64 { return &v }
	years := ComputeYears(Input{}, History{}, "2026-12-22")
	if len(years) != 1 || years[0].DistanceKm != nil || years[0].TotalCents != 0 {
		t.Errorf("leer: %+v", years)
	}
	one := History{Points: []maint.Point{{Date: "2026-01-01", MileageKm: km(500)}}}
	if d := ComputeYears(Input{}, one, "2026-12-22")[0].DistanceKm; d != nil {
		t.Errorf("eine Ablesung: %v", *d)
	}
}
