package cars

import (
	"context"
	"github.com/TigerKnight555/Pistonary/internal/images"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBodySlotsAreBounded(t *testing.T) {
	old := slotWait
	slotWait = 20 * time.Millisecond
	defer func() { slotWait = old }()

	read := func(ctx context.Context) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, "PUT", "/", strings.NewReader("kein Bild"))
		rec := httptest.NewRecorder()
		if _, ok := readImage(rec, req, images.Process); ok {
			t.Fatal("Text als Bild angenommen")
		}
		return rec
	}
	if cap(bodySlots) != 2 {
		t.Fatalf("Plätze: %d", cap(bodySlots))
	}
	bodySlots <- struct{}{}
	if rec := read(context.Background()); rec.Code != http.StatusBadRequest {
		t.Errorf("ein freier Platz: %d %s", rec.Code, rec.Body)
	}
	bodySlots <- struct{}{}
	rec := read(context.Background())
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "Gerade wird ein anderes Bild verarbeitet") {
		t.Errorf("alle belegt: %d %s", rec.Code, rec.Body)
	}
	<-bodySlots
	<-bodySlots
	if len(bodySlots) != 0 {
		t.Error("Platz nicht freigegeben")
	}
}

func TestReadBodyKnownAndUnknownLength(t *testing.T) {
	for name, body := range map[string]io.Reader{
		"mit Länge":  strings.NewReader("abc"),
		"ohne Länge": io.MultiReader(strings.NewReader("abc")),
	} {
		req := httptest.NewRequest("PUT", "/", body)
		data, err := readBody(httptest.NewRecorder(), req)
		if err != nil || string(data) != "abc" {
			t.Errorf("%s: %q %v", name, data, err)
		}
	}
}
