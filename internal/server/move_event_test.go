package server

import (
	"fmt"
	"strings"
	"testing"
)

// Ein Termin mit eventId ersetzt den Eintrag aus „Andere Kosten“, ganz oder gar nicht.
func TestMoveEventToVisit(t *testing.T) {
	k := newKomfort(t)
	base := fmt.Sprintf("/api/cars/%d", k.car)
	other := newCar(t, k.h, k.a, nil)
	expect(t, k.h, "POST", base+"/events", j{"title": "Auspuff", "type": "repair", "date": "2026-08-15", "costCents": 18000}, k.a, 201)
	left := func(want bool) {
		t.Helper()
		if got := expect(t, k.h, "GET", base+"/events", nil, k.a, 200); strings.Contains(got, "Auspuff") != want {
			t.Fatal(got)
		}
	}
	visit := j{"date": "2026-08-15", "eventId": 1, "items": []j{{"typeId": k.types["other"], "costCents": 18000}}}
	expect(t, k.h, "POST", base+"/visits", visit, k.a, 400) // Titel fehlt
	left(true)
	visit["items"] = []j{{"typeId": k.types["other"], "title": "Auspuff", "costCents": 18000}}
	expect(t, k.h, "POST", fmt.Sprintf("/api/cars/%d/visits", other), visit, k.a, 404) // anderes Fahrzeug
	left(true)
	expect(t, k.h, "POST", base+"/visits", visit, k.a, 201)
	left(false)
	expect(t, k.h, "POST", base+"/visits", visit, k.a, 404) // schon verschoben
	if got := expect(t, k.h, "GET", base+"/maintenance", nil, k.a, 200); strings.Count(got, `"title":"Auspuff"`) != 1 {
		t.Fatal(got)
	}
}
