package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
)

type obj = map[string]any

func TestMaintenanceFlow(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")
	car := createCar(t, h, a)
	carB := createCar(t, h, b)

	call := func(method, path string, body any, who []*http.Cookie, want int, out any) {
		t.Helper()
		rec := httpxtest.Call(t, h, method, path, body, who)
		if rec.Code != want {
			t.Fatalf("%s %s: %d, erwartet %d: %s", method, path, rec.Code, want, rec.Body)
		}
		if out != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var types []struct {
		ID  int64
		Key string
	}
	call("GET", "/api/maintenance/types", nil, a, 200, &types)
	if len(types) != 30 {
		t.Fatalf("Standardarten: %d", len(types))
	}
	id := map[string]int64{}
	for _, x := range types {
		id[x.Key] = x.ID
	}
	var custom, foreign struct {
		ID  int64
		Key string
	}
	call("POST", "/api/maintenance/types", obj{"label": "Zusatzheizung", "intervalMonths": 12}, a, 201, &custom)
	call("POST", "/api/maintenance/types", obj{"label": "Fremd"}, b, 201, &foreign)
	if custom.Key != fmt.Sprintf("custom_%d", custom.ID) {
		t.Fatalf("Schlüssel: %s", custom.Key)
	}
	call("POST", "/api/maintenance/types", obj{"label": "zahnriemen"}, a, 400, nil)
	customPath := fmt.Sprintf("/api/maintenance/types/%d", custom.ID)
	call("PUT", customPath, obj{"label": "Standheizung", "intervalMonths": 24}, a, 200, nil)
	call("PUT", customPath, obj{"label": "x"}, b, 404, nil)
	call("DELETE", customPath, obj{}, b, 404, nil)
	call("DELETE", fmt.Sprintf("/api/maintenance/types/%d", id["other"]), obj{}, a, 404, nil)

	visits := fmt.Sprintf("/api/cars/%d/visits", car)
	item := func(typeID int64) obj { return obj{"typeId": typeID} }
	for name, body := range map[string]obj{
		"ohne Position":   {"date": "2026-01-01", "items": []obj{}},
		"doppelt":         {"date": "2026-01-01", "items": []obj{item(id["coolant"]), item(id["coolant"])}},
		"fremde Art":      {"date": "2026-01-01", "items": []obj{item(foreign.ID)}},
		"Sonstiges leer":  {"date": "2026-01-01", "items": []obj{item(id["other"])}},
		"Datum":           {"date": "1.1.2026", "items": []obj{item(id["coolant"])}},
		"negative Kosten": {"date": "2026-01-01", "items": []obj{{"typeId": id["coolant"], "costCents": -1}}},
	} {
		if rec := httpxtest.Call(t, h, "POST", visits, body, a); rec.Code != 400 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	type visit struct {
		ID         int64
		TotalCents int64
		Shop       string
		Items      []obj
		Parts      []obj
	}
	body := obj{"date": "2026-01-02", "mileageKm": 5000, "performedBy": "shop", "shop": "ATU", "laborCents": 1000,
		"items": []obj{
			{"typeId": id["oil_change"], "costCents": 2000, "oilSpec": "5W-30", "oilLiters": 4.5},
			{"typeId": custom.ID},
			{"typeId": id["other"], "title": "Wischwasser"},
			{"typeId": id["other"], "title": "Birne"},
		},
		"parts": []obj{{"name": "Filter", "partNo": "X1", "priceCents": 500}, {"name": ""}}}
	var v visit
	call("POST", visits, body, a, 201, &v)
	if v.TotalCents != 3500 || v.Shop != "ATU" || len(v.Items) != 4 || len(v.Parts) != 1 || v.Items[0]["typeKey"] != "oil_change" {
		t.Fatalf("Termin: %+v", v)
	}
	path := fmt.Sprintf("/api/visits/%d", v.ID)
	call("GET", path, nil, b, 404, nil)
	call("PUT", path, body, b, 404, nil)
	call("DELETE", path, obj{}, b, 404, nil)
	call("POST", visits, body, b, 404, nil)

	var o struct {
		CurrentMileageKm float64
		TotalCents       int64
		Visits           []visit
		Types            []struct {
			Type       struct{ ID int64 }
			Tracked    bool
			TrackedOwn *bool
			Status     string
			Count      int
			Last       *struct{ VisitID int64 }
		}
	}
	overview := fmt.Sprintf("/api/cars/%d/maintenance", car)
	call("GET", overview, nil, b, 404, nil)
	call("GET", overview, nil, a, 200, &o)
	if o.CurrentMileageKm != 5000 || o.TotalCents != 3500 || len(o.Visits) != 1 || len(o.Types) != 31 {
		t.Fatalf("Übersicht: %+v", o)
	}
	find := func(typeID int64) (tracked bool, status string, count int) {
		for _, x := range o.Types {
			if x.Type.ID == typeID {
				return x.Tracked, x.Status, x.Count
			}
		}
		t.Fatalf("Art %d fehlt", typeID)
		return
	}
	if tr, st, n := find(custom.ID); !tr || st == "none" || n != 1 {
		t.Errorf("eigene Art: %v %s %d", tr, st, n)
	}
	own := func(typeID int64) *bool {
		for _, x := range o.Types {
			if x.Type.ID == typeID {
				return x.TrackedOwn
			}
		}
		t.Fatalf("Art %d fehlt", typeID)
		return nil
	}
	setting := fmt.Sprintf("%s/settings/%d", overview, id["coolant"])
	if v := own(id["coolant"]); v != nil {
		t.Errorf("trackedOwn ohne Einstellung: %v", *v)
	}
	call("PUT", setting, obj{"tracked": nil, "active": true}, a, 200, &o)
	if v := own(id["coolant"]); v != nil {
		t.Errorf("trackedOwn bei Standardauswahl: %v", *v)
	}
	call("PUT", setting, obj{"tracked": true, "unrecorded": "due", "intervalCustom": false, "active": true}, a, 200, &o)
	if tr, st, _ := find(id["coolant"]); !tr || st != "overdue" {
		t.Errorf("Kühlmittel: %v %s", tr, st)
	}
	call("PUT", setting, obj{"unrecorded": "later"}, a, 400, nil)
	call("PUT", setting, obj{}, b, 404, nil)
	call("PUT", fmt.Sprintf("%s/settings/%d", overview, foreign.ID), obj{}, a, 404, nil)
	call("PUT", overview+"/tracked", obj{"typeIds": []int64{id["battery"]}}, a, 200, &o)
	if tr, _, _ := find(id["coolant"]); tr {
		t.Error("abgewählt")
	}
	if v := own(id["coolant"]); v == nil || *v {
		t.Errorf("trackedOwn abgewählt: %v", v)
	}
	if tr, _, n := find(id["oil_change"]); tr || n == 0 {
		t.Error("Arten mit Einträgen lassen sich abwählen, die Einträge bleiben")
	}
	call("PUT", overview+"/tracked", obj{"typeIds": []int64{foreign.ID}}, a, 404, nil)

	call("DELETE", customPath, obj{}, a, 409, nil)
	call("PUT", path, obj{"date": "2026-02-01", "items": []obj{item(id["battery"])}}, a, 200, &v)
	if len(v.Items) != 1 || len(v.Parts) != 0 || v.TotalCents != 0 || v.Shop != "" {
		t.Fatalf("Update: %+v", v)
	}
	call("DELETE", customPath, obj{}, a, 204, nil)
	call("DELETE", path, obj{}, a, 204, nil)
	call("GET", path, nil, a, 404, nil)

	// Fahrzeug mit Terminen samt eigener Art lässt sich löschen.
	call("POST", fmt.Sprintf("/api/cars/%d/visits", carB), obj{"date": "2026-01-01", "items": []obj{item(foreign.ID)}}, b, 201, nil)
	call("DELETE", fmt.Sprintf("/api/cars/%d", carB), obj{}, b, 204, nil)
}
