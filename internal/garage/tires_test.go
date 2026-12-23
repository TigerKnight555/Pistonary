package garage

import (
	"strings"
	"testing"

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
		"23a9": false, "231": false, "4026": false} {
		in := TireInput{Name: "x", Season: "summer", DOT: dot}
		if (in.normalize("2026-06-01") == nil) != ok {
			t.Errorf("DOT %q", dot)
		}
	}
}
