package garage

import (
	"strings"
	"testing"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/maint"
)

func ptr[T any](v T) *T { return &v }

func visit(id int64, date string, km *float64, set int64) maint.Visit {
	it := maint.Item{TypeKey: maint.KeyTireChange}
	if set != 0 {
		it.TireSetID.ID = &set
	}
	return maint.Visit{ID: id, Date: date, MileageKm: km, Items: []maint.Item{it}}
}

func TestDeriveKmAndMounted(t *testing.T) {
	sets := []TireSet{{ID: 1, TireInput: TireInput{Season: "summer"}}, {ID: 2, TireInput: TireInput{Season: "winter"}}}
	o := Derive(sets, []maint.Visit{
		visit(3, "2026-04-01", ptr(3000.0), 1),
		visit(1, "2025-04-01", ptr(1000.0), 1),
		visit(2, "2025-10-01", nil, 2),
	}, 3500, "2026-05-01")
	// Satz 1: der erste Abschnitt hat kein Ende, der zweite läuft noch.
	if o.Sets[0].Km != 500 || !o.Sets[0].KmIncomplete || !o.Sets[1].KmIncomplete || o.Sets[1].Km != 0 {
		t.Fatalf("%+v", o.Sets)
	}
	if *o.MountedID != 1 || *o.SuggestedID != 2 {
		t.Fatalf("montiert/Vorschlag: %v %v", *o.MountedID, *o.SuggestedID)
	}
	// Letzter Wechsel ohne Satz: montiert ist unbekannt.
	o = Derive(sets, []maint.Visit{visit(1, "2025-04-01", nil, 1), visit(2, "2025-10-01", nil, 0)}, 0, "2026-05-01")
	if o.MountedID != nil {
		t.Fatal("montiert trotz unbekanntem Wechsel")
	}
}

func TestWarnings(t *testing.T) {
	cases := []struct {
		season, dot string
		tread       *float64
		want        []string
	}{
		{"summer", "0121", nil, nil},
		{"summer", "0120", nil, []string{"soon"}},
		{"summer", "0118", nil, []string{"overdue"}},
		{"summer", "0116", nil, []string{"overdue"}},
		{"summer", "", ptr(3.0), nil},
		{"winter", "", ptr(3.9), []string{"soon"}},
		{"allseason", "", ptr(1.6), []string{"soon"}},
		{"summer", "", ptr(1.5), []string{"overdue"}},
	}
	for _, c := range cases {
		o := Derive([]TireSet{{TireInput: TireInput{Season: c.season, DOT: c.dot, TreadMM: c.tread}}}, nil, 0, "2026-06-01")
		var got []string
		for _, w := range o.Sets[0].Warnings {
			got = append(got, w.Level)
		}
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%+v: %v", c, o.Sets[0].Warnings)
		}
	}
}

func TestDOTValidation(t *testing.T) {
	for dot, ok := range map[string]bool{"": true, "2319": true, "5320": true, "0019": false, "5419": false,
		"23a9": false, "231": true, "001": false, "23": false, "4026": false} {
		in := TireInput{Name: "x", Season: "summer", DOT: dot}
		if (in.normalize("2026-06-01") == nil) != ok {
			t.Errorf("DOT %q", dot)
		}
	}
}

func replacement(id int64, date string, km *float64, set int64) maint.Visit {
	v := visit(id, date, km, set)
	v.Items[0].TypeKey = maint.KeyTireReplacement
	return v
}

func TestDeriveReplacementRestartsKm(t *testing.T) {
	derive := func(visits ...maint.Visit) TireSet {
		sets := []TireSet{{ID: 1, TireInput: TireInput{Season: "summer", KmBefore: ptr(20000.0)}}}
		return Derive(sets, visits, 9000, "2026-05-01").Sets[0]
	}
	old := []maint.Visit{visit(1, "2024-04-01", ptr(1000.0), 1), visit(2, "2024-10-01", ptr(3000.0), 2)}
	// Ersatz im Lager: frühere Abschnitte und km davor zählen nicht.
	if s := derive(append(old, replacement(3, "2025-02-01", nil, 1))...); s.Km != 0 || s.KmIncomplete {
		t.Fatalf("Lager: %+v", s)
	}
	// Ersatz während der Satz montiert ist: ab dem km des Termins.
	s := derive(visit(1, "2025-04-01", ptr(4000.0), 1), replacement(2, "2025-06-01", ptr(5000.0), 1),
		visit(3, "2025-10-01", ptr(7000.0), 2))
	if s.Km != 2000 || s.KmIncomplete {
		t.Fatalf("montiert: %+v", s)
	}
	// Ersatz und Montage im selben Termin.
	both := visit(2, "2026-04-01", ptr(8000.0), 1)
	both.Items = append(both.Items, replacement(2, "", nil, 1).Items...)
	if s := derive(visit(1, "2025-04-01", ptr(4000.0), 1), both); s.Km != 1000 {
		t.Fatalf("selber Termin: %+v", s)
	}
	// Ersatz ohne km-Stand während der Montage: unvollständig.
	if s := derive(visit(1, "2025-04-01", ptr(4000.0), 1), replacement(2, "2025-06-01", nil, 1)); !s.KmIncomplete || s.Km != 0 {
		t.Fatalf("ohne km: %+v", s)
	}
	// Künftiger Ersatz zählt noch nicht.
	if s := derive(replacement(1, "2027-01-01", nil, 1)); s.Km != 20000 {
		t.Fatalf("künftig: %+v", s)
	}
}

func TestDeriveIgnoresFutureChanges(t *testing.T) {
	sets := []TireSet{{ID: 1, TireInput: TireInput{Season: "summer"}}, {ID: 2, TireInput: TireInput{Season: "winter"}}}
	o := Derive(sets, []maint.Visit{visit(1, "2026-04-01", ptr(1000.0), 1), visit(2, "2026-10-01", ptr(2000.0), 2)},
		1500, "2026-05-01")
	if *o.MountedID != 1 || o.Sets[0].Km != 500 || *o.LastChangeDate != "2026-04-01" {
		t.Fatalf("%+v", o)
	}
}

func TestSuggestOnlyMatchingSeason(t *testing.T) {
	set := func(id int64, season string, mounted bool) TireSet {
		return TireSet{ID: id, Mounted: mounted, TireInput: TireInput{Season: season}}
	}
	cases := []struct {
		sets []TireSet
		want int64
	}{
		{[]TireSet{set(1, "winter", false)}, 0},
		{[]TireSet{set(1, "winter", false), set(2, "allseason", false)}, 2},
		{[]TireSet{set(2, "allseason", false), set(3, "summer", false)}, 3},
		{[]TireSet{set(1, "summer", true), set(2, "allseason", true)}, 0},
	}
	for _, c := range cases {
		got := int64(0)
		if p := suggest(c.sets, "winter", time.April); p != nil {
			got = *p
		}
		if got != c.want {
			t.Errorf("%+v: %d", c.sets, got)
		}
	}
}

func TestWarningTextsAndOldDOT(t *testing.T) {
	age := 5.96
	if w := warnings(TireInput{}, &age); len(w) != 0 {
		t.Fatalf("%v", w)
	}
	age = 7.96
	if w := warnings(TireInput{}, &age); !strings.Contains(w[0].Text, "7,9 Jahre") {
		t.Fatalf("%v", w)
	}
	o := Derive([]TireSet{{TireInput: TireInput{Season: "summer", DOT: "238"}}}, nil, 0, "2026-06-01")
	w := o.Sets[0].Warnings
	if len(w) != 1 || w[0].Level != "overdue" || !strings.Contains(w[0].Text, "vor 2000") || o.Sets[0].AgeYears != nil {
		t.Fatalf("%+v", o.Sets[0])
	}
}
