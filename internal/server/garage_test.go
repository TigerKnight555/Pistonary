package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
	"github.com/TigerKnight555/Pistonary/internal/vin"
)

func caller(t *testing.T, h http.Handler) func(method, path string, body any, who []*http.Cookie, want int, out any) {
	return func(method, path string, body any, who []*http.Cookie, want int, out any) {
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
}

func TestGarageExtrasFlow(t *testing.T) {
	h := newServer(t)
	call := caller(t, h)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")
	car := createCar(t, h, a)
	other := createCar(t, h, a)
	base := fmt.Sprintf("/api/cars/%d", car)

	type set struct {
		ID      int64
		Mounted bool
		Km      float64
	}
	var summer, winter, foreign set
	call("POST", base+"/tires", obj{"name": "Sommer", "season": "summer"}, a, 201, &summer)
	call("POST", base+"/tires", obj{"name": "Winter", "season": "winter", "kmBefore": 1000, "storage": "Keller"}, a, 201, &winter)
	call("POST", fmt.Sprintf("/api/cars/%d/tires", other), obj{"name": "Anderes", "season": "winter"}, a, 201, &foreign)
	call("POST", base+"/tires", obj{"name": "x", "season": "summer", "dot": "9920"}, a, 400, nil)
	call("GET", base+"/tires", nil, b, 404, nil)
	call("PUT", fmt.Sprintf("/api/tires/%d", summer.ID), obj{"name": "x", "season": "summer"}, b, 404, nil)
	call("DELETE", fmt.Sprintf("/api/tires/%d", summer.ID), obj{}, b, 404, nil)

	var types []struct {
		ID  int64
		Key string
	}
	call("GET", "/api/maintenance/types", nil, a, 200, &types)
	id := map[string]int64{}
	for _, x := range types {
		id[x.Key] = x.ID
	}
	type visit struct {
		ID    int64
		Items []struct {
			TireSeason *string
			TireSetID  *int64
		}
	}
	item := func(set any) []obj {
		return []obj{{"typeId": id["tire_change"], "tireSeason": "summer", "tireSetId": set}}
	}
	call("POST", base+"/visits", obj{"date": "2026-04-01", "mileageKm": 10000, "items": item(foreign.ID)}, a, 400, nil)
	var first, second visit
	call("POST", base+"/visits", obj{"date": "2026-04-01", "mileageKm": 10000, "items": item(summer.ID)}, a, 201, &first)
	call("POST", base+"/visits", obj{"date": "2026-10-01", "mileageKm": 15000, "items": item(winter.ID)}, a, 201, &second)
	// Die Saison folgt dem Satz; andere Arten bekommen keinen.
	if *second.Items[0].TireSeason != "winter" || *second.Items[0].TireSetID != winter.ID {
		t.Fatalf("Position: %+v", second.Items[0])
	}
	var plain visit
	call("POST", base+"/visits", obj{"date": "2026-11-01", "mileageKm": 17000,
		"items": []obj{{"typeId": id["coolant"], "tireSetId": summer.ID}}}, a, 201, &plain)
	if plain.Items[0].TireSetID != nil {
		t.Fatal("Satz an Kühlmittel")
	}
	// Älterer Client ohne den Schlüssel: die Zuordnung bleibt.
	var edited visit
	call("PUT", fmt.Sprintf("/api/visits/%d", second.ID), obj{"date": "2026-10-01", "mileageKm": 15000,
		"items": []obj{{"typeId": id["tire_change"], "tireSeason": "winter"}}}, a, 200, &edited)
	if edited.Items[0].TireSetID == nil || *edited.Items[0].TireSetID != winter.ID {
		t.Fatalf("Zuordnung verloren: %+v", edited.Items[0])
	}

	var overview struct {
		Sets        []set
		MountedID   *int64
		SuggestedID *int64
	}
	call("GET", base+"/tires", nil, a, 200, &overview)
	km := map[int64]float64{}
	for _, s := range overview.Sets {
		km[s.ID] = s.Km
	}
	if *overview.MountedID != winter.ID || *overview.SuggestedID != summer.ID || km[summer.ID] != 5000 || km[winter.ID] != 3000 {
		t.Fatalf("Übersicht: %+v %v", overview, km)
	}
	// Korrigierte Saison eines Satzes zieht bei seinen Reifenwechseln mit.
	setPath := fmt.Sprintf("/api/tires/%d", winter.ID)
	var fixed struct{ Visits []visit }
	for _, season := range []string{"allseason", "winter"} {
		call("PUT", setPath, obj{"name": "Winter", "season": season}, a, 200, nil)
		call("GET", base+"/maintenance", nil, a, 200, &fixed)
		for _, v := range fixed.Visits {
			if v.ID == second.ID && *v.Items[0].TireSeason != season {
				t.Fatalf("Saison %s: %+v", season, v.Items[0])
			}
		}
	}
	call("DELETE", fmt.Sprintf("/api/tires/%d", winter.ID), obj{}, a, 204, nil)
	var maintenance struct{ Visits []visit }
	call("GET", base+"/maintenance", nil, a, 200, &maintenance)
	for _, v := range maintenance.Visits {
		if v.ID == second.ID && (v.Items[0].TireSetID != nil || *v.Items[0].TireSeason != "winter") {
			t.Fatalf("nach dem Löschen: %+v", v.Items[0])
		}
	}

	var eq struct{ ID int64 }
	call("POST", base+"/equipment", obj{"name": "Außenspiegel"}, a, 201, &eq)
	call("POST", base+"/equipment", obj{"name": "AUẞENSPIEGEL"}, a, 400, nil)
	call("PUT", fmt.Sprintf("/api/equipment/%d", eq.ID), obj{"name": "außenspiegel", "state": "removed"}, a, 200, nil)
	call("PUT", fmt.Sprintf("/api/equipment/%d", eq.ID), obj{"name": "x"}, b, 404, nil)
	call("GET", base+"/equipment", nil, b, 404, nil)

	var val struct{ ID int64 }
	call("POST", base+"/valuations", obj{"date": "2026-01-01", "valueCents": 500000, "source": "Gutachten"}, a, 201, &val)
	call("POST", base+"/valuations", obj{"date": "1.1.2026", "valueCents": 1}, a, 400, nil)
	call("DELETE", fmt.Sprintf("/api/valuations/%d", val.ID), obj{}, b, 404, nil)

	// Kosten seit dem Kauf: die Ausgabe davor zählt nicht.
	call("PUT", base, obj{"manufacturer": "Toyota", "model": "Celica", "purchaseDate": "2026-03-01"}, a, 200, nil)
	call("POST", base+"/expenses", obj{"date": "2026-01-01", "description": "vorher", "amountCents": 100}, a, 201, nil)
	call("POST", base+"/expenses", obj{"date": "2026-05-01", "description": "nachher", "amountCents": 200}, a, 201, nil)
	var since struct{ ExpensesCents int64 }
	call("GET", base+"/costs/since-purchase", nil, a, 200, &since)
	if since.ExpensesCents != 200 {
		t.Fatalf("seit Kauf: %+v", since)
	}

	var export map[string][]obj
	rec := httpxtest.Call(t, h, "GET", "/api/export", nil, a)
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	export = map[string][]obj{}
	for _, key := range []string{"cars", "tireSets", "equipment", "valuations"} {
		var rows []obj
		if err := json.Unmarshal(raw[key], &rows); err != nil || len(rows) == 0 {
			t.Fatalf("Export %s: %v %s", key, err, raw[key])
		}
		export[key] = rows
	}
	if _, ok := export["cars"][0]["vin"]; !ok {
		t.Fatalf("Export ohne FIN: %v", export["cars"][0])
	}

	// Fahrzeug löschen nimmt alles mit.
	call("DELETE", base, obj{}, a, 204, nil)
	call("GET", base+"/tires", nil, a, 404, nil)
}

func TestVINLookupAndCarFieldsSurviveOldClients(t *testing.T) {
	var requests []string
	answer := `{"Results":[{"Make":"TOYOTA","ModelYear":"1991","EngineHP":"135","Trim":"","Note":"Not Applicable","Unbenutzt":"x","ErrorText":"` + strings.Repeat("ä", 500) + `"}]}`
	nhtsa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.String())
		if strings.HasPrefix(answer, "!") {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		w.Write([]byte(answer))
	}))
	defer nhtsa.Close()
	h := New(Deps{DB: storagetest.Open(t), Config: config.Config{AllowSignup: true, DataDir: t.TempDir()},
		VIN: vin.Client{BaseURL: nhtsa.URL}})
	call := caller(t, h)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")
	path := fmt.Sprintf("/api/cars/%d", createCar(t, h, a))
	lookup := path + "/vin/lookup"

	type car struct {
		VIN, ColorName, EngineCode string
		VinData                    map[string]string
		VinFetchedAt               *string
	}
	var c car
	call("POST", lookup, obj{}, a, 400, nil) // noch keine FIN
	full := obj{"manufacturer": "Toyota", "model": "Celica", "year": 1991, "vin": " jt2st87f5m0012345 ",
		"colorName": "Rot", "engineCode": "5S"}
	call("PUT", path, full, a, 200, &c)
	if c.VIN != "JT2ST87F5M0012345" {
		t.Fatalf("FIN: %q", c.VIN)
	}
	call("POST", lookup, obj{}, b, 404, nil)
	if len(requests) != 0 {
		t.Fatal("Abfrage ohne Berechtigung")
	}
	call("POST", lookup, obj{}, a, 200, &c)
	if requests[0] != "/api/vehicles/DecodeVinValues/JT2ST87F5M0012345?format=json&modelyear=1991" {
		t.Fatalf("Adresse: %s", requests[0])
	}
	if len(c.VinData) != 4 || len([]rune(c.VinData["ErrorText"])) != 200 || c.VinData["EngineHP"] != "135" || c.VinFetchedAt == nil {
		t.Fatalf("Daten: %+v", c)
	}
	var all []car
	call("GET", "/api/cars", nil, a, 200, &all)
	if len(all) != 1 || all[0].VinData != nil || all[0].VinFetchedAt == nil {
		t.Fatalf("Liste: %+v", all)
	}
	// Älterer Client: fehlende Schlüssel erhalten den Stand.
	call("PUT", path, obj{"manufacturer": "Toyota", "model": "Celica"}, a, 200, &c)
	if c.VIN == "" || c.ColorName != "Rot" || c.EngineCode != "5S" || c.VinData == nil {
		t.Fatalf("überschrieben: %+v", c)
	}
	for _, bad := range []string{"!", "kein json", `{"Results":[]}`, strings.Repeat(" ", 1<<20+1)} {
		answer = bad
		call("POST", lookup, obj{}, a, 502, nil)
	}
	// Neue FIN: die alte Antwort verfällt, Leeren ist möglich.
	c = car{}
	call("PUT", path, obj{"manufacturer": "Toyota", "model": "Celica", "vin": "ABC123", "colorName": ""}, a, 200, &c)
	if c.VIN != "ABC123" || c.ColorName != "" || c.VinData != nil || c.VinFetchedAt != nil {
		t.Fatalf("nach Wechsel: %+v", c)
	}
	n := len(requests)
	call("POST", lookup, obj{}, a, 400, nil)
	if len(requests) != n {
		t.Fatal("ungültige FIN gesendet")
	}
}
