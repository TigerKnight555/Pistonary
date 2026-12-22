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
	check := func(months int, want Summary, per100 int64) {
		t.Helper()
		got := Compute(in, months, "2026-12-22")
		if got.Per100KmCents == nil || *got.Per100KmCents != per100 {
			t.Errorf("%d Monate je 100 km: %v", months, got.Per100KmCents)
		}
		got.Per100KmCents = nil
		if got != want {
			t.Errorf("%d Monate: %+v, erwartet %+v", months, got, want)
		}
	}
	// 3 Monate: ohne die Januar-Tankung; Fixkosten 30001*3/12 = 7500,25.
	check(3, Summary{Months: 3, FuelCents: 11000, MaintenanceCents: 9000, FixedCents: 7500, TotalCents: 27500, PerMonthCents: 9167}, 1500) // (6000 ohne erste Tankung + 9000) / 1000 km
	// Gesamt: Januar bis Dezember = 12 Monate.
	check(0, Summary{Months: 12, FuelCents: 15000, MaintenanceCents: 9000, FixedCents: 30001, TotalCents: 54001, PerMonthCents: 4500}, 333) // (5000+6000+9000) / 6000 km
}

func TestComputeEmpty(t *testing.T) {
	got := Compute(Input{}, 0, "2026-12-22")
	if got != (Summary{Months: 1}) {
		t.Errorf("leer: %+v", got)
	}
}

func TestPer100Unknown(t *testing.T) {
	km := func(v float64) *float64 { return &v }
	for name, entries := range map[string][]Entry{
		"eine Tankung": {{Category: Fuel, Date: "2026-12-01", Cents: 5000, MileageKm: km(100)},
			{Category: Maintenance, Date: "2026-12-02", Cents: 100}},
		"Strecke 0": {{Category: Fuel, Date: "2026-12-01", Cents: 5000, MileageKm: km(100)},
			{Category: Fuel, Date: "2026-12-02", Cents: 5000, MileageKm: km(100)}},
	} {
		if got := Compute(Input{Entries: entries}, 0, "2026-12-22"); got.Per100KmCents != nil {
			t.Errorf("%s: %d", name, *got.Per100KmCents)
		}
	}
}

func TestPer100NoIntermediateRounding(t *testing.T) {
	km := func(v float64) *float64 { return &v }
	got := Compute(Input{Entries: []Entry{
		{Category: Fuel, Date: "2026-12-01", Cents: 1, MileageKm: km(0)},
		{Category: Fuel, Date: "2026-12-02", Cents: 1000, MileageKm: km(700)},
	}}, 0, "2026-12-22")
	// 1000 * 100 / 700 = 142,86
	if got.Per100KmCents == nil || *got.Per100KmCents != 143 {
		t.Errorf("je 100 km: %v", got.Per100KmCents)
	}
}

func TestMonthsCappedByAge(t *testing.T) {
	tax := int64(12000)
	bought := func(d string) *string { return &d }
	check := func(name string, in Input, months, wantMonths int, wantFixed int64) {
		t.Helper()
		got := Compute(in, months, "2026-12-22")
		if got.Months != wantMonths || got.FixedCents != wantFixed || got.PerMonthCents != 1000 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// Gekauft im Oktober: Oktober bis Dezember = 3 Monate.
	young := Input{TaxCents: &tax, PurchaseDate: bought("2026-10-05")}
	check("jung, Jahr", young, 12, 3, 3000)
	check("jung, gesamt", young, 0, 3, 3000)
	check("jung, Monat", young, 1, 1, 1000)
	// Ohne Kaufdatum zählt der erste Eintrag.
	first := Input{TaxCents: &tax, Entries: []Entry{{Category: Maintenance, Date: "2026-11-30", Cents: 0}}}
	check("erster Eintrag", first, 12, 2, 2000)
	// Das frühere der beiden Daten gilt.
	first.PurchaseDate = bought("2026-09-01")
	check("Kauf vor Eintrag", first, 12, 4, 4000)
	// Ohne beides: ein Monat.
	check("ohne Daten", Input{TaxCents: &tax}, 12, 1, 1000)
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

func TestPeriodIgnoresFutureEntries(t *testing.T) {
	km := func(v float64) *float64 { return &v }
	in := Input{Entries: []Entry{
		{Category: Fuel, Date: "2026-12-01", Cents: 1000, MileageKm: km(0)},
		{Category: Fuel, Date: "2026-12-22", Cents: 2000, MileageKm: km(500)},
		{Category: Fuel, Date: "2026-12-23", Cents: 4000, MileageKm: km(900)},
		{Category: Maintenance, Date: "2027-01-10", Cents: 100},
		{Category: Events, Date: "2027-01-10", Cents: 200},
		{Category: Expenses, Date: "2027-01-10", Cents: 300},
	}}
	for _, months := range []int{1, 3, 6, 12} {
		got := Compute(in, months, "2026-12-22")
		// Nur die Einträge bis heute: 1000 + 2000; je 100 km 2000/500 km.
		if got.TotalCents != 3000 || got.MaintenanceCents != 0 || got.EventsCents != 0 || got.ExpensesCents != 0 {
			t.Errorf("%d Monate: %+v", months, got)
		}
		if got.Per100KmCents == nil || *got.Per100KmCents != 400 {
			t.Errorf("%d Monate je 100 km: %v", months, got.Per100KmCents)
		}
	}
	if got := Compute(in, 0, "2026-12-22"); got.TotalCents != 7600 {
		t.Errorf("Gesamt: %+v", got)
	}
}

func TestPer100OnlyBetweenRefuelings(t *testing.T) {
	km := func(v float64) *float64 { return &v }
	got := Compute(Input{Entries: []Entry{
		{Category: Maintenance, Date: "2026-10-31", Cents: 100000}, // vor der ersten Tankung
		{Category: Events, Date: "2026-11-01", Cents: 300},         // Tag der ersten Tankung
		{Category: Fuel, Date: "2026-11-01", Cents: 5000, MileageKm: km(1000)},
		{Category: Fuel, Date: "2026-12-01", Cents: 6000, MileageKm: km(3000)},
		{Category: Maintenance, Date: "2026-12-01", Cents: 700}, // Tag der letzten Tankung
		{Category: Events, Date: "2026-12-02", Cents: 90000},    // nach der letzten Tankung
	}}, 0, "2026-12-22")
	// (6000 + 300 + 700) * 100 / 2000 km = 350
	if got.Per100KmCents == nil || *got.Per100KmCents != 350 {
		t.Errorf("je 100 km: %v", got.Per100KmCents)
	}
	if got.MaintenanceCents != 100700 || got.EventsCents != 90300 {
		t.Errorf("Summen: %+v", got)
	}
}
