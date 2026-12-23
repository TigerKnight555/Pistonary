package maint

import (
	"net/http"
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

func (h *Handler) Routes(mux httpx.Router, require func(http.Handler) http.Handler) {
	route := func(pattern string, f func(http.ResponseWriter, *http.Request) (int, any, error)) {
		mux.Handle(pattern, require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			status, body, err := f(w, r)
			switch {
			case err != nil:
				httpx.WriteAppError(w, err)
			case status == http.StatusNoContent:
				w.WriteHeader(status)
			default:
				httpx.WriteJSON(w, status, body)
			}
		})))
	}
	route("GET /api/maintenance/types", h.types)
	route("POST /api/maintenance/types", h.createType)
	route("PUT /api/maintenance/types/{id}", h.updateType)
	route("DELETE /api/maintenance/types/{id}", h.deleteType)
	route("GET /api/cars/{id}/maintenance", h.overview)
	route("GET /api/cars/{id}/maintenance/types", h.carTypes)
	route("PUT /api/cars/{id}/maintenance/settings/{typeId}", h.saveSetting)
	route("PUT /api/cars/{id}/maintenance/tracked", h.setTracked)
	route("POST /api/cars/{id}/visits", h.createVisit)
	route("GET /api/visits/{id}", h.visit)
	route("PUT /api/visits/{id}", h.updateVisit)
	route("DELETE /api/visits/{id}", h.deleteVisit)
}

func userID(r *http.Request) int64 {
	u, _ := auth.UserFrom(r.Context())
	return u.ID
}

func pathID(r *http.Request, name string) (int64, error) {
	id, ok := httpx.PathID(r, name)
	if !ok {
		return 0, apperr.ErrNotFound
	}
	return id, nil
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

func (h *Handler) types(_ http.ResponseWriter, r *http.Request) (int, any, error) {
	out, err := h.Store.Types(r.Context(), userID(r))
	return http.StatusOK, out, err
}

func (h *Handler) carTypes(_ http.ResponseWriter, r *http.Request) (int, any, error) {
	carID, err := pathID(r, "id")
	if err != nil {
		return 0, nil, err
	}
	out, err := h.Store.CarTypes(r.Context(), userID(r), carID)
	return http.StatusOK, out, err
}

func (h *Handler) createType(w http.ResponseWriter, r *http.Request) (int, any, error) {
	var in TypeInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return 0, nil, err
	}
	t, err := h.Store.CreateType(r.Context(), userID(r), in)
	return http.StatusCreated, t, err
}

func (h *Handler) updateType(w http.ResponseWriter, r *http.Request) (int, any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return 0, nil, err
	}
	var in TypeInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return 0, nil, err
	}
	t, err := h.Store.UpdateType(r.Context(), userID(r), id, in)
	return http.StatusOK, t, err
}

func (h *Handler) deleteType(_ http.ResponseWriter, r *http.Request) (int, any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, h.Store.DeleteType(r.Context(), userID(r), id)
}

// overviewOf antwortet mit dem aktuellen Wartungsstand des Fahrzeugs.
func (h *Handler) overviewOf(r *http.Request, carID int64) (int, any, error) {
	o, err := h.Store.Overview(r.Context(), userID(r), carID, h.today())
	return http.StatusOK, o, err
}

func (h *Handler) overview(_ http.ResponseWriter, r *http.Request) (int, any, error) {
	carID, err := pathID(r, "id")
	if err != nil {
		return 0, nil, err
	}
	return h.overviewOf(r, carID)
}

func (h *Handler) saveSetting(w http.ResponseWriter, r *http.Request) (int, any, error) {
	carID, err := pathID(r, "id")
	if err != nil {
		return 0, nil, err
	}
	typeID, err := pathID(r, "typeId")
	if err != nil {
		return 0, nil, err
	}
	var in SettingInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return 0, nil, err
	}
	if err := h.Store.SaveSetting(r.Context(), userID(r), carID, typeID, in); err != nil {
		return 0, nil, err
	}
	return h.overviewOf(r, carID)
}

func (h *Handler) setTracked(w http.ResponseWriter, r *http.Request) (int, any, error) {
	carID, err := pathID(r, "id")
	if err != nil {
		return 0, nil, err
	}
	var in struct {
		TypeIDs []int64 `json:"typeIds"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return 0, nil, err
	}
	if in.TypeIDs == nil {
		return 0, nil, apperr.Invalid("Feld „typeIds“ fehlt.")
	}
	if err := h.Store.SetTracked(r.Context(), userID(r), carID, in.TypeIDs); err != nil {
		return 0, nil, err
	}
	return h.overviewOf(r, carID)
}

func (h *Handler) createVisit(w http.ResponseWriter, r *http.Request) (int, any, error) {
	carID, err := pathID(r, "id")
	if err != nil {
		return 0, nil, err
	}
	var in VisitInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return 0, nil, err
	}
	v, err := h.Store.CreateVisit(r.Context(), userID(r), carID, in)
	return http.StatusCreated, v, err
}

func (h *Handler) visit(_ http.ResponseWriter, r *http.Request) (int, any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return 0, nil, err
	}
	v, err := h.Store.Visit(r.Context(), userID(r), id)
	return http.StatusOK, v, err
}

func (h *Handler) updateVisit(w http.ResponseWriter, r *http.Request) (int, any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return 0, nil, err
	}
	var in VisitInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return 0, nil, err
	}
	v, err := h.Store.UpdateVisit(r.Context(), userID(r), id, in)
	return http.StatusOK, v, err
}

func (h *Handler) deleteVisit(_ http.ResponseWriter, r *http.Request) (int, any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, h.Store.DeleteVisit(r.Context(), userID(r), id)
}
