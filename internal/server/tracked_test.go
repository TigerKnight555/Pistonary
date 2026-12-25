package server

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

// Eigene Arten mit Einträgen lassen sich abwählen, auch ohne gespeicherte
// Einstellung (z. B. nach dem Import), und kommen mit einem neuen Eintrag zurück.
func TestDeselectOwnType(t *testing.T) {
	e := newShareEnv(t)
	base := fmt.Sprintf("/api/cars/%d", newCar(t, e.h, e.owner, nil))
	newType := func(label string) int64 {
		return e.create(e.owner, "/api/maintenance/types", j{"label": label, "intervalMonths": 24})
	}
	used, unused := newType("Hohlraum"), newType("Politur")
	visit := func(date string) {
		t.Helper()
		expect(t, e.h, "POST", base+"/visits", j{"date": date, "items": []j{{"typeId": used}}}, e.owner, 201)
	}
	tracked := func() []int64 {
		t.Helper()
		var o struct {
			Types []struct {
				Type       struct{ ID int64 }
				Tracked    bool
				TrackedOwn *bool
			}
		}
		if err := json.Unmarshal([]byte(e.get(e.owner, base+"/maintenance")), &o); err != nil {
			t.Fatal(err)
		}
		ids := []int64{}
		for _, x := range o.Types {
			if x.Tracked {
				ids = append(ids, x.Type.ID)
			}
			if x.Type.ID == unused && x.TrackedOwn != nil {
				t.Error("Einstellung für ungenutzte eigene Art gespeichert")
			}
		}
		return ids
	}
	visit("2026-01-02")
	if !slices.Contains(tracked(), used) {
		t.Fatal("Art mit Eintrag fehlt")
	}
	for range 2 {
		expect(t, e.h, "PUT", base+"/maintenance/tracked", j{"typeIds": []int64{}}, e.owner, 200)
		if ids := tracked(); len(ids) != 0 {
			t.Fatalf("trotz Abwahl sichtbar: %v", ids)
		}
	}
	visit("2026-02-02")
	if ids := tracked(); !slices.Equal(ids, []int64{used}) {
		t.Fatalf("nach neuem Eintrag: %v", ids)
	}
}
