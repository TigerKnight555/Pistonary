package costs

import (
	"net/http"
	"slices"
	"strconv"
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
	mux.Handle("GET /api/cars/{id}/costs", require(http.HandlerFunc(h.get)))
	mux.Handle("GET /api/cars/{id}/costs/years", require(http.HandlerFunc(h.years)))
	mux.Handle("GET /api/cars/{id}/costs/since-purchase", require(http.HandlerFunc(h.sincePurchase)))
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

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	carID, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	months := 0
	if q := r.URL.Query().Get("months"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || !slices.Contains(Periods, n) {
			httpx.WriteAppError(w, apperr.Invalid("Unbekannter Zeitraum."))
			return
		}
		months = n
	}
	u, _ := auth.UserFrom(r.Context())
	out, err := h.Store.Summary(r.Context(), u.ID, carID, months, h.today())
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) years(w http.ResponseWriter, r *http.Request) {
	carID, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	u, _ := auth.UserFrom(r.Context())
	out, err := h.Store.Years(r.Context(), u.ID, carID, h.today())
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) sincePurchase(w http.ResponseWriter, r *http.Request) {
	carID, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	u, _ := auth.UserFrom(r.Context())
	out, err := h.Store.SincePurchase(r.Context(), u.ID, carID, h.today())
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
