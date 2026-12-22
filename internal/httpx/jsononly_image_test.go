package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestJSONOnlyImagesOnlyOnImageUpload(t *testing.T) {
	h := JSONOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	cases := []struct {
		method, path string
		want         int
	}{
		{"PUT", "/api/cars/1/image", 204},
		{"POST", "/api/cars/1/image", 415},
		{"DELETE", "/api/cars/1/image", 415},
		{"PUT", "/api/cars/1", 415},
		{"POST", "/api/cars", 415},
		{"PUT", "/api/cars/1/image/x", 415},
		{"PUT", "/api/cars/1/2/image", 415},
		{"PUT", "/x/api/cars/1/image", 415},
		{"POST", "/api/auth/login", 415},
	}
	for _, c := range cases {
		for _, ct := range []string{"image/jpeg", "image/png"} {
			req := httptest.NewRequest(c.method, c.path, nil)
			req.Header.Set("Content-Type", ct)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != c.want {
				t.Errorf("%s %s %s: %d, erwartet %d", c.method, c.path, ct, rec.Code, c.want)
			}
		}
	}
}
