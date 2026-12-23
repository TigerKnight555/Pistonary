package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/backup"
	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/storage"
)

func backupServer(t *testing.T) (http.Handler, *backup.Service) {
	t.Helper()
	dir := t.TempDir()
	db, err := storage.Open(filepath.Join(dir, "pistonary.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := backup.New(context.Background(), db.DB, dir, "", "v2.6.0")
	return New(Deps{DB: db, Config: config.Config{AllowSignup: true, DataDir: dir}, Backup: s}), s
}

func TestBackupAdminOnly(t *testing.T) {
	h, _ := backupServer(t)
	register(t, h, "admin@example.org")
	user := register(t, h, "user@example.org")
	for _, c := range [][2]string{
		{"GET", "/api/system/backup"}, {"PUT", "/api/system/backup/settings"}, {"POST", "/api/system/backup/run"},
		{"GET", "/api/system/backup/files/pistonary-20260101-000000.zip"},
		{"DELETE", "/api/system/backup/files/pistonary-20260101-000000.zip"},
		{"POST", "/api/system/backup/restore/upload"}, {"POST", "/api/system/backup/restore/check"},
		{"POST", "/api/system/backup/restore/confirm"}, {"POST", "/api/system/backup/restore/cancel"},
	} {
		if rec := httpxtest.Call(t, h, c[0], c[1], nil, nil); rec.Code != 401 {
			t.Errorf("%s %s ohne Login: %d", c[0], c[1], rec.Code)
		}
		if rec := httpxtest.Call(t, h, c[0], c[1], nil, user); rec.Code != 403 {
			t.Errorf("%s %s als Benutzer: %d", c[0], c[1], rec.Code)
		}
	}
}

func TestBackupAPI(t *testing.T) {
	h, s := backupServer(t)
	admin := register(t, h, "admin@example.org")
	restarted := false
	s.Restart = func() { restarted = true }

	rec := httpxtest.Call(t, h, "POST", "/api/system/backup/run", nil, admin)
	var st backup.Status
	json.Unmarshal(rec.Body.Bytes(), &st)
	if rec.Code != 200 || len(st.Files) != 1 || st.LastSuccess == nil {
		t.Fatalf("run: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), filepath.Base(s.DataDir)) {
		t.Errorf("Serverpfad im Status: %s", rec.Body)
	}
	file := "/api/system/backup/files/" + st.Files[0].Name

	rec = httpxtest.Call(t, h, "PUT", "/api/system/backup/settings", map[string]any{"enabled": true, "time": "04:00", "keep": 5}, admin)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"time":"04:00"`) {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body)
	}
	if rec = httpxtest.Call(t, h, "PUT", "/api/system/backup/settings", map[string]any{"enabled": true, "time": "x", "keep": 5}, admin); rec.Code != 400 {
		t.Fatalf("ungültig: %d", rec.Code)
	}

	rec = httpxtest.Call(t, h, "GET", file, nil, admin)
	zip := rec.Body.Bytes()
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") || !bytes.HasPrefix(zip, []byte("PK")) {
		t.Fatalf("download: %d %v", rec.Code, rec.Header())
	}
	if rec = httpxtest.Call(t, h, "GET", "/api/system/backup/files/..%2Fpistonary.db", nil, admin); rec.Code != 404 {
		t.Fatalf("fremde Datei: %d", rec.Code)
	}

	upload := func(path, contentType string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, bytes.NewReader(zip))
		req.Header.Set("Content-Type", contentType)
		for _, c := range admin {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec = upload("/api/system/backup/run", "application/zip"); rec.Code != 415 {
		t.Fatalf("zip auf anderem Pfad: %d", rec.Code)
	}
	if rec = upload(backup.UploadPath, "text/plain"); rec.Code != 415 {
		t.Fatalf("text/plain: %d", rec.Code)
	}
	rec = upload(backup.UploadPath, "application/zip")
	var staged backup.Staged
	json.Unmarshal(rec.Body.Bytes(), &staged)
	if rec.Code != 200 || staged.Token == "" || staged.Preview.Counts.Users != 1 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	if rec = httpxtest.Call(t, h, "POST", "/api/system/backup/restore/cancel", map[string]string{"token": staged.Token}, admin); rec.Code != 204 {
		t.Fatalf("cancel: %d", rec.Code)
	}
	confirm := func(token string) int {
		return httpxtest.Call(t, h, "POST", "/api/system/backup/restore/confirm",
			map[string]string{"token": token, "confirm": backup.ConfirmWord}, admin).Code
	}
	if code := confirm(staged.Token); code != 400 {
		t.Fatalf("verworfen: %d", code)
	}
	rec = httpxtest.Call(t, h, "POST", "/api/system/backup/restore/check", map[string]string{"file": st.Files[0].Name}, admin)
	json.Unmarshal(rec.Body.Bytes(), &staged)
	if rec.Code != 200 {
		t.Fatalf("check: %d %s", rec.Code, rec.Body)
	}
	if code := confirm(staged.Token); code != 202 || !restarted {
		t.Fatalf("confirm: %d", code)
	}
	if rec = httpxtest.Call(t, h, "DELETE", file, nil, admin); rec.Code != 409 {
		t.Fatalf("delete während Wiederherstellung: %d", rec.Code)
	}
	if rec = httpxtest.Call(t, h, "POST", "/api/cars", map[string]any{"manufacturer": "Toyota", "model": "Celica"}, admin); rec.Code != 503 {
		t.Fatalf("Schreiben während Wiederherstellung: %d", rec.Code)
	}
	instance := func(h http.Handler) string {
		return httpxtest.Call(t, h, "GET", "/api/system/instance", nil, nil).Body.String()
	}
	other, _ := backupServer(t)
	// Zufällig, keine Startzeit: mindestens 26 Zeichen.
	if a, b := instance(h), instance(other); a == b || len(a) < len(`{"instance":""}`)+26 {
		t.Fatalf("instance: %s %s", a, b)
	}
}

func TestExportOnlyOwnData(t *testing.T) {
	h, _ := backupServer(t)
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")
	for _, u := range []struct {
		cookies []*http.Cookie
		model   string
	}{{a, "Celica"}, {b, "Fremdwagen"}} {
		rec := httpxtest.Call(t, h, "POST", "/api/cars", map[string]any{"manufacturer": "Toyota", "model": u.model}, u.cookies)
		if rec.Code != 201 {
			t.Fatal(rec.Body)
		}
	}
	httpxtest.Call(t, h, "POST", "/api/cars/1/refuelings",
		map[string]any{"date": "2026-01-02", "liters": 40, "priceCents": 7000, "mileageKm": 1000}, a)
	rec := httpxtest.Call(t, h, "POST", "/api/cars/1/visits",
		map[string]any{"date": "2026-01-03", "performedBy": "self", "items": []map[string]any{{"typeId": 1}},
			"parts": []map[string]any{{"name": "Ölfilter"}}}, a)
	if rec.Code >= 300 {
		t.Fatal(rec.Body)
	}

	rec = httpxtest.Call(t, h, "GET", "/api/export", nil, a)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("export: %d %v", rec.Code, rec.Header())
	}
	for _, want := range []string{"Celica", "a@example.org", `"liters":40`, "Ölfilter", `"type_key":"oil_change"`} {
		if !strings.Contains(body, want) {
			t.Errorf("fehlt: %s in %s", want, body)
		}
	}
	for _, not := range []string{"Fremdwagen", "b@example.org", "password", "$2a$", "token"} {
		if strings.Contains(body, not) {
			t.Errorf("enthält %q", not)
		}
	}
	if rec = httpxtest.Call(t, h, "GET", "/api/export", nil, nil); rec.Code != 401 {
		t.Fatalf("ohne Login: %d", rec.Code)
	}
}
