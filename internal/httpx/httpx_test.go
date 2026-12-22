package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

func TestJSONOnly(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := JSONOnly(ok)
	cases := []struct {
		method, ct string
		want       int
	}{
		{"GET", "", 204},
		{"POST", "text/plain", 415},
		{"POST", "application/x-www-form-urlencoded", 415},
		{"POST", "application/json", 204},
		{"DELETE", "application/json; charset=utf-8", 204},
		{"PUT", "image/jpeg", 204},
		{"PUT", "image/png", 204},
		{"PUT", "image/gif", 415},
		{"PUT", "image/jpegx", 415},
		{"POST", "multipart/form-data; boundary=x", 415},
		{"PUT", "", 415},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "/api/cars/1/image", strings.NewReader("{}"))
		if c.ct != "" {
			req.Header.Set("Content-Type", c.ct)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %q: %d, erwartet %d", c.method, c.ct, rec.Code, c.want)
		}
	}
}

func TestWriteAppError(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{apperr.Invalid("kaputt"), 400},
		{apperr.ErrNotFound, 404},
		{apperr.ErrForbidden, 403},
		{errors.New("boom"), 500},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		WriteAppError(rec, c.err)
		if rec.Code != c.want {
			t.Errorf("%v: %d, erwartet %d", c.err, rec.Code, c.want)
		}
	}
	rec := httptest.NewRecorder()
	WriteAppError(rec, apperr.Invalid("kaputt"))
	if !strings.Contains(rec.Body.String(), `"error":"kaputt"`) {
		t.Errorf("Body: %s", rec.Body)
	}
}
