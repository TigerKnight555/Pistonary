package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
)

func TestLogbookFlow(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")
	car := createCar(t, h, a)
	path := func(s string) string { return fmt.Sprintf("/api/cars/%d/%s", car, s) }

	create := func(kind string, body obj) string {
		t.Helper()
		rec := httpxtest.Call(t, h, "POST", path(kind), body, a)
		var out struct{ ID int64 }
		if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("%s anlegen: %d %s", kind, rec.Code, rec.Body)
		}
		return fmt.Sprintf("/api/%s/%d", kind, out.ID)
	}
	event := obj{"title": "Steinschlag", "type": "repair", "date": "2026-02-01", "mileageKm": 77777, "costCents": 1234}
	expense := obj{"date": "2026-02-02", "description": "Stellplatz", "category": "Parken", "amountCents": 500}
	ev, ex := create("events", event), create("expenses", expense)

	for _, c := range []struct {
		method, path string
		body         any
		foreign      bool
		want         int
	}{
		{"GET", path("events"), nil, false, 200},
		{"GET", path("events"), nil, true, 404},
		{"GET", path("expenses"), nil, true, 404},
		{"POST", path("events"), event, true, 404},
		{"POST", path("expenses"), expense, true, 404},
		{"POST", path("events"), obj{"title": "x", "type": "flux", "date": "2026-01-01"}, false, 400},
		{"POST", path("expenses"), obj{"description": "x", "date": "2026-01-01"}, false, 400},
		{"PUT", ev, event, true, 404},
		{"PUT", ev, event, false, 200},
		{"PUT", ex, expense, true, 404},
		{"PUT", ex, obj{"date": "2026-02-02", "description": "x", "amountCents": -1}, false, 400},
		{"PUT", ex, expense, false, 200},
		{"GET", path("costs/years"), nil, false, 200},
		{"GET", path("costs/years"), nil, true, 404},
		{"DELETE", ev, obj{}, true, 404},
		{"DELETE", ex, obj{}, true, 404},
	} {
		who := a
		if c.foreign {
			who = b
		}
		if rec := httpxtest.Call(t, h, c.method, c.path, c.body, who); rec.Code != c.want {
			t.Errorf("%s %s: %d %s", c.method, c.path, rec.Code, rec.Body)
		}
	}

	has := func(p, want string) {
		t.Helper()
		if rec := httpxtest.Call(t, h, "GET", p, nil, a); !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s ohne %s: %s", p, want, rec.Body)
		}
	}
	// Ereignisse zählen zum aktuellen Stand.
	has(path("maintenance"), `"currentMileageKm":77777`)
	has(path("costs"), `"eventsCents":1234,"expensesCents":500`)

	for _, p := range []string{ev, ex} {
		if rec := httpxtest.Call(t, h, "DELETE", p, obj{}, a); rec.Code != 204 {
			t.Errorf("löschen %s: %d", p, rec.Code)
		}
	}
}
