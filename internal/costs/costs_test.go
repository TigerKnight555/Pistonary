package costs

import "testing"

func TestCompute(t *testing.T) {
	km := func(v float64) *float64 { return &v }
	cents := func(v int64) *int64 { return &v }
	in := Input{
		TaxCents: cents(10000), InsuranceCents: cents(20001),
		Entries: []Entry{
			{Category: Fuel, Date: "2026-12-10", Cents: 6000, MileageKm: km(11000)},
			{Category: Fuel, Date: "2026-11-01", Cents: 5000, MileageKm: km(10000)},
			{Category: Fuel, Date: "2026-01-15", Cents: 4000, MileageKm: km(5000)},
			{Category: Maintenance, Date: "2026-12-01", Cents: 9000},
		},
	}
	check := func(months int, want Summary, perKm int64) {
		t.Helper()
		got := Compute(in, months, "2026-12-22")
		if got.PerKmCents == nil || *got.PerKmCents != perKm {
			t.Errorf("%d Monate je km: %v", months, got.PerKmCents)
		}
		got.PerKmCents = nil
		if got != want {
			t.Errorf("%d Monate: %+v, erwartet %+v", months, got, want)
		}
	}
	// 3 Monate: ohne die Januar-Tankung; Fixkosten 30001*3/12 = 7500,25.
	check(3, Summary{Months: 3, FuelCents: 11000, MaintenanceCents: 9000, FixedCents: 7500, TotalCents: 27500, PerMonthCents: 9167}, 20)
	// Gesamt: Januar bis Dezember = 12 Monate.
	check(0, Summary{Months: 12, FuelCents: 15000, MaintenanceCents: 9000, FixedCents: 30001, TotalCents: 54001, PerMonthCents: 4500}, 4)
}

func TestComputeEmpty(t *testing.T) {
	got := Compute(Input{}, 0, "2026-12-22")
	if got != (Summary{Months: 1}) {
		t.Errorf("leer: %+v", got)
	}
}

func TestMonths(t *testing.T) {
	for _, c := range []struct {
		a    string
		want int
	}{{"2026-12-01", 1}, {"2026-11-30", 2}, {"2025-12-31", 13}, {"2027-05-01", 1}} {
		if got := monthsBetween(c.a, "2026-12-22"); got != c.want {
			t.Errorf("%s: %d", c.a, got)
		}
	}
	if got := addMonths("2026-03-31", -1); got != "2026-02-28" {
		t.Errorf("Monatsende: %s", got)
	}
}
