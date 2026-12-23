package prefs

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func patch(t *testing.T, s string) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestParseDefaultsAndInvalidValues(t *testing.T) {
	for _, stored := range []string{"", "{}", "null", "kaputt",
		`{"theme":"pink","soonDays":-1,"soonKm":99999,"chartViews":[],"colors":{"primary":"red"},"unit":null}`} {
		if got := Parse(stored); !reflect.DeepEqual(got, Default()) {
			t.Errorf("%q: %+v", stored, got)
		}
	}
}

func TestMergeKeepsUnknownAndUntouched(t *testing.T) {
	out, err := Merge(`{"future":{"a":1},"theme":"dark"}`, patch(t, `{"soonDays":0,"soonKm":0}`))
	if err != nil {
		t.Fatal(err)
	}
	s := Parse(out)
	if s.Theme != "dark" || s.SoonDays != 0 || s.SoonKm != 0 || !strings.Contains(out, `"future":{"a":1}`) {
		t.Fatalf("%s %+v", out, s)
	}
}

func TestMergeRejects(t *testing.T) {
	for _, p := range []string{`{"theme":"x"}`, `{"colors":{"primary":"#12345","secondary":"#000000","accent":"#000000"}}`,
		`{"colors":{"primary":"#000000","secondary":"#000000","accent":"#000000","x":1}}`, `{"soonDays":366}`,
		`{"soonKm":20001}`, `{"soonKm":1.5}`, `{"chartTypes":[]}`, `{"chartViews":["cons","nix"]}`, `{"neu":1}`,
		`{"selectedCarId":0}`, `{"autoColor":null}`} {
		if _, err := Merge("{}", patch(t, p)); err == nil {
			t.Errorf("%s: kein Fehler", p)
		}
	}
}

func TestMergeResetsWithNull(t *testing.T) {
	out, err := Merge(`{"selectedCarId":3,"colors":{"primary":"#000000","secondary":"#000000","accent":"#000000"}}`,
		patch(t, `{"selectedCarId":null,"colors":null}`))
	if s := Parse(out); err != nil || s.SelectedCarID != nil || s.Colors != nil {
		t.Fatalf("%s %v", out, err)
	}
}

func TestMergeStoresNormalisedValues(t *testing.T) {
	got, err := Merge(`{}`, map[string]json.RawMessage{"chartTypes": json.RawMessage(`["bar","line","bar"]`)})
	if err != nil || got != `{"chartTypes":["line","bar"]}` {
		t.Fatal(got, err)
	}
	long := `["line"` + strings.Repeat(`,"line"`, 100) + `]`
	if _, err := Merge(`{}`, map[string]json.RawMessage{"chartTypes": json.RawMessage(long)}); err == nil {
		t.Fatal("überlange Liste angenommen")
	}
	full := `{"alt":"` + strings.Repeat("x", maxStored) + `"}`
	if _, err := Merge(full, map[string]json.RawMessage{"soonKm": json.RawMessage(`5`)}); err == nil {
		t.Fatal("übergroße Einstellungen angenommen")
	}
}
