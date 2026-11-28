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
)

func newServer(t *testing.T) http.Handler {
	return New(Deps{DB: storagetest.Open(t), Config: config.Config{AllowSignup: true}})
}

func register(t *testing.T, h http.Handler, email string) []*http.Cookie {
	t.Helper()
	rec := httpxtest.Call(t, h, "POST", "/api/auth/register",
		map[string]string{"name": "Test", "email": email, "password": "geheim123"}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s: %d %s", email, rec.Code, rec.Body)
	}
	return rec.Result().Cookies()
}

func TestHealthz(t *testing.T) {
	rec := httpxtest.Call(t, newServer(t), "GET", "/healthz", nil, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("healthz: %d %s", rec.Code, rec.Body)
	}
}

func TestUnknownAPIIsJSON404(t *testing.T) {
	rec := httpxtest.Call(t, newServer(t), "GET", "/api/gibtsnicht", nil, nil)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), `"error"`) {
		t.Fatalf("unbekannter Endpunkt: %d %s", rec.Code, rec.Body)
	}
}

func TestCarsRequireLogin(t *testing.T) {
	if rec := httpxtest.Call(t, newServer(t), "GET", "/api/cars", nil, nil); rec.Code != 401 {
		t.Fatalf("ohne Login: %d", rec.Code)
	}
}

func TestCarFlow(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")

	opts := httpxtest.Call(t, h, "GET", "/api/cars/options", nil, a)
	if opts.Code != 200 || !strings.Contains(opts.Body.String(), "Diesel") {
		t.Fatalf("options: %d %s", opts.Code, opts.Body)
	}

	cr := httpxtest.Call(t, h, "POST", "/api/cars",
		map[string]any{"manufacturer": "Toyota", "model": "Celica", "year": 1991, "fuel": "Benzin"}, a)
	if cr.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", cr.Code, cr.Body)
	}
	var car struct {
		ID      int64  `json:"id"`
		OdoUnit string `json:"odoUnit"`
	}
	json.Unmarshal(cr.Body.Bytes(), &car)
	if car.ID == 0 || car.OdoUnit != "km" {
		t.Fatalf("create Body: %s", cr.Body)
	}
	path := fmt.Sprintf("/api/cars/%d", car.ID)

	var list []map[string]any
	json.Unmarshal(httpxtest.Call(t, h, "GET", "/api/cars", nil, a).Body.Bytes(), &list)
	if len(list) != 1 {
		t.Fatalf("Liste: %v", list)
	}
	if body := httpxtest.Call(t, h, "GET", "/api/cars", nil, b).Body.String(); strings.TrimSpace(body) != "[]" {
		t.Fatalf("fremde Liste: %s", body)
	}

	upd := httpxtest.Call(t, h, "PUT", path, map[string]any{"manufacturer": "Toyota", "model": "Celica GT", "year": 1991}, a)
	if upd.Code != 200 || !strings.Contains(upd.Body.String(), "Celica GT") {
		t.Fatalf("update: %d %s", upd.Code, upd.Body)
	}
	if bad := httpxtest.Call(t, h, "PUT", path, map[string]any{"manufacturer": "Toyota"}, a); bad.Code != 400 {
		t.Fatalf("update ohne Modell: %d", bad.Code)
	}
	if unknown := httpxtest.Call(t, h, "PUT", path, map[string]any{"manufacturer": "T", "model": "C", "foo": 1}, a); unknown.Code != 400 {
		t.Fatalf("unbekanntes Feld: %d", unknown.Code)
	}

	if rec := httpxtest.Call(t, h, "GET", path, nil, b); rec.Code != 404 {
		t.Fatalf("fremdes Fahrzeug lesen: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "DELETE", path, nil, b); rec.Code != 404 {
		t.Fatalf("fremdes Fahrzeug löschen: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "DELETE", path, nil, a); rec.Code != http.StatusNoContent {
		t.Fatalf("löschen: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "GET", path, nil, a); rec.Code != 404 {
		t.Fatalf("nach Löschen: %d", rec.Code)
	}
}

func TestCarsPostRequiresJSONContentType(t *testing.T) {
	h := newServer(t)
	a := register(t, h, "ct@example.org")
	req := httptest.NewRequest("POST", "/api/cars", strings.NewReader(`{"manufacturer":"T","model":"C"}`))
	req.Header.Set("Content-Type", "text/plain")
	for _, c := range a {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("erwartet 415, bekam %d %s", rec.Code, rec.Body)
	}
}
