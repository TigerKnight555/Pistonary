package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
)

func createCar(t *testing.T, h http.Handler, cookies []*http.Cookie) int64 {
	t.Helper()
	rec := httpxtest.Call(t, h, "POST", "/api/cars", map[string]any{"manufacturer": "Toyota", "model": "Celica"}, cookies)
	var c struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &c)
	if rec.Code != http.StatusCreated || c.ID == 0 {
		t.Fatalf("Fahrzeug anlegen: %d %s", rec.Code, rec.Body)
	}
	return c.ID
}

func TestRefuelingRequireLogin(t *testing.T) {
	h := newServer(t)
	for _, p := range []string{"/api/cars/1/refuelings", "/api/cars/1/refuelings.csv", "/api/cars/1/fuel/stats"} {
		if rec := httpxtest.Call(t, h, "GET", p, nil, nil); rec.Code != 401 {
			t.Errorf("%s ohne Login: %d", p, rec.Code)
		}
	}
}

func TestRefuelingFlow(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")
	car := createCar(t, h, a)
	base := fmt.Sprintf("/api/cars/%d/refuelings", car)

	if body := httpxtest.Call(t, h, "GET", base, nil, a).Body.String(); strings.TrimSpace(body) != "[]" {
		t.Fatalf("leere Liste: %s", body)
	}
	cr := httpxtest.Call(t, h, "POST", base, map[string]any{
		"date": "2026-01-10", "liters": 40.5, "priceCents": 6075, "mileageKm": 1500, "station": "Aral", "grade": "Super E10",
		"notes": "Zeile\nzwei"}, a)
	if cr.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", cr.Code, cr.Body)
	}
	var ref struct {
		ID         int64 `json:"id"`
		CarID      int64 `json:"carId"`
		PriceCents int64 `json:"priceCents"`
	}
	json.Unmarshal(cr.Body.Bytes(), &ref)
	if ref.ID == 0 || ref.CarID != car || ref.PriceCents != 6075 {
		t.Fatalf("create Body: %s", cr.Body)
	}
	one := httpxtest.Call(t, h, "POST", base, map[string]any{"date": "2026-01-01", "liters": 30, "priceCents": 4500, "mileageKm": 1000}, a)
	if one.Code != 201 {
		t.Fatal(one.Body)
	}

	var list []map[string]any
	json.Unmarshal(httpxtest.Call(t, h, "GET", base, nil, a).Body.Bytes(), &list)
	if len(list) != 2 || list[0]["date"] != "2026-01-01" {
		t.Fatalf("Liste: %v", list)
	}

	for name, body := range map[string]map[string]any{
		"Liter 0":      {"date": "2026-01-10", "liters": 0, "priceCents": 1, "mileageKm": 1},
		"Datum":        {"date": "10.01.2026", "liters": 1, "priceCents": 1, "mileageKm": 1},
		"unbekannt":    {"date": "2026-01-10", "liters": 1, "priceCents": 1, "mileageKm": 1, "foo": 1},
		"negativer km": {"date": "2026-01-10", "liters": 1, "priceCents": 1, "mileageKm": -5},
	} {
		if rec := httpxtest.Call(t, h, "POST", base, body, a); rec.Code != 400 {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}

	path := fmt.Sprintf("/api/refuelings/%d", ref.ID)
	upd := map[string]any{"date": "2026-01-11", "liters": 41, "priceCents": 6100, "mileageKm": 1510, "partial": true}
	if rec := httpxtest.Call(t, h, "PUT", path, upd, a); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"partial":true`) {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}

	// fremder Benutzer
	if rec := httpxtest.Call(t, h, "GET", base, nil, b); rec.Code != 404 {
		t.Errorf("fremde Liste: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "POST", base, upd, b); rec.Code != 404 {
		t.Errorf("fremdes create: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "PUT", path, upd, b); rec.Code != 404 {
		t.Errorf("fremdes update: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "DELETE", path, nil, b); rec.Code != 404 {
		t.Errorf("fremdes delete: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "GET", fmt.Sprintf("/api/cars/%d/fuel/stats", car), nil, b); rec.Code != 404 {
		t.Errorf("fremde Statistik: %d", rec.Code)
	}

	if rec := httpxtest.Call(t, h, "DELETE", path, nil, a); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "DELETE", path, nil, a); rec.Code != 404 {
		t.Fatalf("zweites delete: %d", rec.Code)
	}
}

func TestRefuelingBatch(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	car := createCar(t, h, a)
	path := fmt.Sprintf("/api/cars/%d/refuelings/batch", car)
	item := func(date string) map[string]any {
		return map[string]any{"date": date, "liters": 40, "priceCents": 6000, "mileageKm": 1000}
	}

	rec := httpxtest.Call(t, h, "POST", path, map[string]any{"items": []any{item("2026-01-01"), item("2026-01-02")}}, a)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"imported":2`) {
		t.Fatalf("batch: %d %s", rec.Code, rec.Body)
	}
	bad := httpxtest.Call(t, h, "POST", path, map[string]any{"items": []any{item("2026-01-03"), item("2026-01-04"), item("nope")}}, a)
	if bad.Code != 400 || !strings.Contains(bad.Body.String(), "Zeile 3") {
		t.Fatalf("batch mit Fehler: %d %s", bad.Code, bad.Body)
	}
	var list []any
	json.Unmarshal(httpxtest.Call(t, h, "GET", fmt.Sprintf("/api/cars/%d/refuelings", car), nil, a).Body.Bytes(), &list)
	if len(list) != 2 {
		t.Fatalf("ungültiger Batch hat gespeichert: %d", len(list))
	}
}

func TestFuelStatsAndCSV(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	car := createCar(t, h, a)
	items := []any{
		map[string]any{"date": "2026-01-01", "liters": 40, "priceCents": 6000, "mileageKm": 1000, "station": "Aral"},
		map[string]any{"date": "2026-01-10", "liters": 30, "priceCents": 4350, "mileageKm": 1500, "station": "Jet", "grade": "Super E10", "notes": "mit; Semikolon"},
		map[string]any{"date": "2026-01-20", "liters": 20, "priceCents": 3000, "mileageKm": 1700, "partial": true},
	}
	if rec := httpxtest.Call(t, h, "POST", fmt.Sprintf("/api/cars/%d/refuelings/batch", car), map[string]any{"items": items}, a); rec.Code != 201 {
		t.Fatal(rec.Body)
	}

	stats := fmt.Sprintf("/api/cars/%d/fuel/stats", car)
	rec := httpxtest.Call(t, h, "GET", stats+"?view=cons&range=all", nil, a)
	var st struct {
		Points []struct {
			Date  string
			Value float64
		}
		Avg         *float64
		Consumption *float64
		Stations    []struct{ Station string }
	}
	if rec.Code != 200 {
		t.Fatalf("stats: %d %s", rec.Code, rec.Body)
	}
	json.Unmarshal(rec.Body.Bytes(), &st)
	if len(st.Points) != 1 || st.Points[0].Date != "2026-01-10" || st.Points[0].Value != 6 || st.Consumption == nil || *st.Consumption != 6 {
		t.Fatalf("stats Body: %s", rec.Body)
	}
	if len(st.Stations) != 2 || st.Stations[0].Station != "Jet" {
		t.Fatalf("Stationen: %s", rec.Body)
	}
	for _, q := range []string{"?view=x&range=all", "?view=cons&range=x"} {
		if rec := httpxtest.Call(t, h, "GET", stats+q, nil, a); rec.Code != 400 {
			t.Errorf("%s: %d", q, rec.Code)
		}
	}
	if rec := httpxtest.Call(t, h, "GET", stats, nil, a); rec.Code != 200 {
		t.Errorf("Defaults: %d", rec.Code)
	}

	csv := httpxtest.Call(t, h, "GET", fmt.Sprintf("/api/cars/%d/refuelings.csv", car), nil, a)
	if csv.Code != 200 || !strings.Contains(csv.Header().Get("Content-Disposition"), "attachment") ||
		!strings.HasPrefix(csv.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("csv Header: %d %v", csv.Code, csv.Header())
	}
	lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(csv.Body.String(), "\xef\xbb\xbf")), "\r\n")
	if lines[0] != "Datum;Liter;Preis;Kilometerstand (km);Teiltankung;Lücke;Sorte;Tankstelle;Notiz" || len(lines) != 4 {
		t.Fatalf("csv: %q", lines)
	}
	if lines[2] != `10.01.2026;30,00;43,50;1500;nein;Nein;Super E10;Jet;"mit; Semikolon"` {
		t.Fatalf("csv Zeile: %q", lines[2])
	}
	if lines[3] != "20.01.2026;20,00;30,00;1700;ja;Nein;;;" {
		t.Fatalf("csv Teiltankung: %q", lines[3])
	}
	other := register(t, h, "b@example.org")
	if rec := httpxtest.Call(t, h, "GET", fmt.Sprintf("/api/cars/%d/refuelings.csv", car), nil, other); rec.Code != 404 {
		t.Errorf("fremder CSV-Export: %d", rec.Code)
	}
}

func TestCSVFormulaInjectionMissedAndMileage(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	car := createCar(t, h, a)
	items := []any{
		map[string]any{"date": "2026-01-01", "liters": 40, "priceCents": 6000, "mileageKm": 1609.344, "missed": true,
			"grade": "=1+1", "station": "+49", "notes": "@x"},
		map[string]any{"date": "2026-01-02", "liters": 40, "priceCents": 6000, "mileageKm": 1700, "grade": "-5", "station": "A=B", "notes": "'=y"},
	}
	if rec := httpxtest.Call(t, h, "POST", fmt.Sprintf("/api/cars/%d/refuelings/batch", car), map[string]any{"items": items}, a); rec.Code != 201 {
		t.Fatal(rec.Body)
	}
	body := httpxtest.Call(t, h, "GET", fmt.Sprintf("/api/cars/%d/refuelings.csv", car), nil, a).Body.String()
	for _, want := range []string{
		"01.01.2026;40,00;60,00;1609,34;nein;Ja;'=1+1;'+49;'@x\r\n",
		"02.01.2026;40,00;60,00;1700;nein;Nein;'-5;A=B;'=y\r\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("fehlt %q in %q", want, body)
		}
	}
}
