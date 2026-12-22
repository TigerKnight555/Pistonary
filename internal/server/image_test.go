package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

func upload(h http.Handler, path, contentType string, body io.Reader, cookies []*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest("PUT", path, body)
	req.Header.Set("Content-Type", contentType)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCarImageFlow(t *testing.T) {
	dir := t.TempDir()
	db := storagetest.Open(t)
	h := New(Deps{DB: db, Config: config.Config{AllowSignup: true, DataDir: dir}})
	a := register(t, h, "a@example.org")
	b := register(t, h, "b@example.org")
	files := func() int {
		e, err := os.ReadDir(string(uploads.In(dir)))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return len(e)
	}
	var car struct {
		ID           int64   `json:"id"`
		ImageVersion *string `json:"imageVersion"`
	}
	cr := httpxtest.Call(t, h, "POST", "/api/cars", map[string]any{"manufacturer": "VW", "model": "Golf"}, a)
	if cr.Code != 201 || !strings.Contains(cr.Body.String(), `"imageVersion":null`) {
		t.Fatalf("create: %d %s", cr.Code, cr.Body)
	}
	json.Unmarshal(cr.Body.Bytes(), &car)
	carPath := fmt.Sprintf("/api/cars/%d", car.ID)
	path := carPath + "/image"

	var jpg, pngb bytes.Buffer
	jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 50, 40)), nil)
	png.Encode(&pngb, image.NewGray(image.Rect(0, 0, 50, 40)))

	if rec := httpxtest.Call(t, h, "GET", path, nil, a); rec.Code != 404 {
		t.Fatalf("ohne Bild: %d", rec.Code)
	}
	for name, c := range map[string]struct {
		ct      string
		body    []byte
		cookies []*http.Cookie
		want    int
	}{
		"ohne Login": {"image/jpeg", jpg.Bytes(), nil, 401},
		"fremd":      {"image/jpeg", jpg.Bytes(), b, 404},
		"urlencoded": {"application/x-www-form-urlencoded", jpg.Bytes(), a, 415},
		"multipart":  {"multipart/form-data; boundary=x", jpg.Bytes(), a, 415},
		"text":       {"text/plain", jpg.Bytes(), a, 415},
		"json":       {"application/json", []byte("{}"), a, 415},
		"kein Bild":  {"image/jpeg", []byte("hallo"), a, 400},
		"zu groß":    {"image/jpeg", make([]byte, 10<<20+1), a, 413},
	} {
		if rec := upload(h, path, c.ct, bytes.NewReader(c.body), c.cookies); rec.Code != c.want {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	// Ohne Content-Length greift MaxBytesReader.
	chunked := io.MultiReader(bytes.NewReader(make([]byte, 10<<20+1)))
	if rec := upload(h, path, "image/jpeg", chunked, a); rec.Code != 413 || !strings.Contains(rec.Body.String(), "10 MB") {
		t.Errorf("zu groß ohne Länge: %d %s", rec.Code, rec.Body)
	}
	if files() != 0 {
		t.Fatalf("Reste: %d", files())
	}

	rec := upload(h, path, "image/png", bytes.NewReader(pngb.Bytes()), a)
	json.Unmarshal(rec.Body.Bytes(), &car)
	if rec.Code != 200 || car.ImageVersion == nil || len(*car.ImageVersion) != 16 || files() != 1 {
		t.Fatalf("Upload: %d %s", rec.Code, rec.Body)
	}
	first := *car.ImageVersion

	get := httpxtest.Call(t, h, "GET", path+"?v="+first, nil, a)
	if get.Code != 200 || get.Header().Get("Content-Type") != "image/jpeg" ||
		get.Header().Get("X-Content-Type-Options") != "nosniff" ||
		get.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" {
		t.Fatalf("GET: %d %v", get.Code, get.Header())
	}
	if _, err := jpeg.Decode(get.Body); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"", "?v=999", "?v=" + first[:8]} {
		if cc := httpxtest.Call(t, h, "GET", path+q, nil, a).Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("%q: %q", q, cc)
		}
	}
	if rec := httpxtest.Call(t, h, "GET", path, nil, b); rec.Code != 404 {
		t.Errorf("fremdes Bild: %d", rec.Code)
	}
	if rec := httpxtest.Call(t, h, "GET", path, nil, nil); rec.Code != 401 {
		t.Errorf("Bild ohne Login: %d", rec.Code)
	}

	// Ersetzen: neue Version, alte Datei weg.
	rec = upload(h, path, "image/jpeg", bytes.NewReader(jpg.Bytes()), a)
	json.Unmarshal(rec.Body.Bytes(), &car)
	if rec.Code != 200 || *car.ImageVersion == first || files() != 1 {
		t.Fatalf("Ersetzen: %d %s, %d Dateien", rec.Code, rec.Body, files())
	}
	if body := httpxtest.Call(t, h, "GET", "/api/cars", nil, a).Body.String(); !strings.Contains(body, `"imageVersion":"`+*car.ImageVersion+`"`) {
		t.Errorf("Liste: %s", body)
	}

	if rec := httpxtest.Call(t, h, "DELETE", path, nil, b); rec.Code != 404 {
		t.Errorf("fremd löschen: %d", rec.Code)
	}
	for range 2 { // idempotent
		if rec := httpxtest.Call(t, h, "DELETE", path, nil, a); rec.Code != 204 || files() != 0 {
			t.Fatalf("löschen: %d, %d Dateien", rec.Code, files())
		}
	}

	upload(h, path, "image/jpeg", bytes.NewReader(jpg.Bytes()), a)
	if rec := httpxtest.Call(t, h, "DELETE", carPath, nil, a); rec.Code != 204 || files() != 0 {
		t.Fatalf("Fahrzeug löschen: %d, %d Dateien", rec.Code, files())
	}
}

// Ein langsamer Upload darf länger dauern als das ReadTimeout des Servers.
func TestSlowUploadExtendsDeadline(t *testing.T) {
	db := storagetest.Open(t)
	h := New(Deps{DB: db, Config: config.Config{AllowSignup: true, DataDir: t.TempDir()}})
	a := register(t, h, "a@example.org")
	httpxtest.Call(t, h, "POST", "/api/cars", map[string]any{"manufacturer": "VW", "model": "Golf"}, a)
	srv := httptest.NewUnstartedServer(h)
	srv.Config.ReadTimeout = 200 * time.Millisecond
	srv.Config.WriteTimeout = 200 * time.Millisecond
	srv.Start()
	defer srv.Close()

	var jpg bytes.Buffer
	jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 50, 40)), nil)
	body, w := io.Pipe()
	go func() {
		w.Write(jpg.Bytes()[:10])
		time.Sleep(600 * time.Millisecond)
		w.Write(jpg.Bytes()[10:])
		w.Close()
	}()
	req, _ := http.NewRequest("PUT", srv.URL+"/api/cars/1/image", body)
	req.ContentLength = int64(jpg.Len())
	req.Header.Set("Content-Type", "image/jpeg")
	for _, c := range a {
		req.AddCookie(c)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		msg, _ := io.ReadAll(res.Body)
		t.Fatalf("%d %s", res.StatusCode, msg)
	}
}
