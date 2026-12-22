package fuel

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Europe/Berlin auch im schlanken Container

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

type Handler struct {
	Store *Store
	Now   func() time.Time // nil = aktuelle Zeit; in Tests überschreibbar
}

func (h *Handler) Routes(mux *http.ServeMux, require func(http.Handler) http.Handler) {
	mux.Handle("GET /api/cars/{id}/refuelings", require(http.HandlerFunc(h.list)))
	mux.Handle("POST /api/cars/{id}/refuelings", require(http.HandlerFunc(h.create)))
	mux.Handle("POST /api/cars/{id}/refuelings/batch", require(http.HandlerFunc(h.batch)))
	mux.Handle("GET /api/cars/{id}/refuelings.csv", require(http.HandlerFunc(h.exportCSV)))
	mux.Handle("GET /api/cars/{id}/fuel/stats", require(http.HandlerFunc(h.stats)))
	mux.Handle("PUT /api/refuelings/{id}", require(http.HandlerFunc(h.update)))
	mux.Handle("DELETE /api/refuelings/{id}", require(http.HandlerFunc(h.remove)))
}

func userID(r *http.Request) int64 {
	u, _ := auth.UserFrom(r.Context())
	return u.ID
}

// today ist das heutige Kalenderdatum in Deutschland.
func (h *Handler) today() string {
	now := time.Now
	if h.Now != nil {
		now = h.Now
	}
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		loc = time.Local
	}
	return now().In(loc).Format(time.DateOnly)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	carID, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	out, err := h.Store.List(r.Context(), userID(r), carID)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	carID, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	ref, err := h.Store.Create(r.Context(), userID(r), carID, in)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, ref)
}

func (h *Handler) batch(w http.ResponseWriter, r *http.Request) {
	carID, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	var body struct {
		Items []Input `json:"items"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	n, err := h.Store.Batch(r.Context(), userID(r), carID, body.Items)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]int{"imported": n})
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	ref, err := h.Store.Update(r.Context(), userID(r), id, in)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ref)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	if err := h.Store.Delete(r.Context(), userID(r), id); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	carID, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	q := r.URL.Query()
	view, rng := q.Get("view"), q.Get("range")
	if view == "" {
		view = "cons"
	}
	if rng == "" {
		rng = "year"
	}
	st, err := h.Store.Stats(r.Context(), userID(r), carID, view, rng, h.today())
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

// csvHeader ist die Kopfzeile des Exports.
var csvHeader = []string{"Datum", "Liter", "Preis", "Kilometerstand (km)", "Teiltankung", "Lücke", "Sorte", "Tankstelle", "Notiz"}

// csvSafe verhindert, dass Tabellenprogramme einen Freitext als Formel ausführen.
// Der CSV-Import im Frontend entfernt genau dieses Apostroph wieder.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func deNum(v float64, decimals int) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', decimals, 64), ".", ",", 1)
}

func germanDate(iso string) string {
	t, err := time.Parse(time.DateOnly, iso)
	if err != nil {
		return iso
	}
	return t.Format("02.01.2006")
}

func (h *Handler) exportCSV(w http.ResponseWriter, r *http.Request) {
	carID, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	refs, err := h.Store.List(r.Context(), userID(r), carID)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF}) // BOM: Excel erkennt sonst UTF-8 (Umlaute) nicht
	cw := csv.NewWriter(&buf)
	cw.Comma = ';'
	cw.UseCRLF = true
	_ = cw.Write(csvHeader)
	for _, x := range refs {
		partial := "nein"
		if x.Partial {
			partial = "ja"
		}
		missed := "Nein"
		if x.Missed {
			missed = "Ja"
		}
		// Höchstens 2 Nachkommastellen: genau 3 läse der Import beim km-Stand als Tausendertrenner.
		km := math.Round(x.MileageKm*100) / 100
		_ = cw.Write([]string{germanDate(x.Date), deNum(x.Liters, 2), deNum(float64(x.PriceCents)/100, 2),
			deNum(km, -1), partial, missed, csvSafe(x.Grade), csvSafe(x.Station), csvSafe(x.Notes)})
	}
	cw.Flush()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="tankungen-%d.csv"`, carID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
