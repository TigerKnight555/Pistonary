package garage

import (
	"context"
	"net/http"
	"time"
	_ "time/tzdata" // Europe/Berlin auch im schlanken Container

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

type Handler struct{ Store *Store }

func today() string {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		loc = time.Local
	}
	return time.Now().In(loc).Format(time.DateOnly)
}

type action func(w http.ResponseWriter, r *http.Request, userID, id int64) (int, any, error)

func route(mux *http.ServeMux, require func(http.Handler) http.Handler, pattern string, f action) {
	mux.Handle(pattern, require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpx.PathID(r, "id")
		if !ok {
			httpx.WriteAppError(w, apperr.ErrNotFound)
			return
		}
		u, _ := auth.UserFrom(r.Context())
		status, body, err := f(w, r, u.ID, id)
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

// crud registriert Anlegen, Ändern und Löschen; save bekommt carID oder id.
func crud[In, Out any](mux *http.ServeMux, require func(http.Handler) http.Handler, name string,
	save func(ctx context.Context, userID, carID, id int64, in In) (Out, error),
	remove func(ctx context.Context, userID, id int64) error) {
	write := func(status int, create bool) action {
		return func(w http.ResponseWriter, r *http.Request, userID, id int64) (int, any, error) {
			var in In
			if err := httpx.DecodeJSON(w, r, &in); err != nil {
				return 0, nil, err
			}
			carID := int64(0)
			if create {
				carID, id = id, 0
			}
			out, err := save(r.Context(), userID, carID, id, in)
			return status, out, err
		}
	}
	route(mux, require, "POST /api/cars/{id}/"+name, write(http.StatusCreated, true))
	route(mux, require, "PUT /api/"+name+"/{id}", write(http.StatusOK, false))
	route(mux, require, "DELETE /api/"+name+"/{id}", func(_ http.ResponseWriter, r *http.Request, userID, id int64) (int, any, error) {
		return http.StatusNoContent, nil, remove(r.Context(), userID, id)
	})
}

func (h *Handler) Routes(mux *http.ServeMux, require func(http.Handler) http.Handler) {
	route(mux, require, "GET /api/cars/{id}/tires", func(_ http.ResponseWriter, r *http.Request, userID, carID int64) (int, any, error) {
		out, err := h.Store.Tires(r.Context(), userID, carID, today())
		return http.StatusOK, out, err
	})
	route(mux, require, "GET /api/cars/{id}/equipment", func(_ http.ResponseWriter, r *http.Request, userID, carID int64) (int, any, error) {
		out, err := h.Store.Equipment(r.Context(), userID, carID)
		return http.StatusOK, out, err
	})
	route(mux, require, "GET /api/cars/{id}/valuations", func(_ http.ResponseWriter, r *http.Request, userID, carID int64) (int, any, error) {
		out, err := h.Store.Valuations(r.Context(), userID, carID)
		return http.StatusOK, out, err
	})
	route(mux, require, "GET /api/cars/{id}/catalog", func(_ http.ResponseWriter, r *http.Request, userID, carID int64) (int, any, error) {
		out, err := h.Store.Catalog(r.Context(), userID, carID)
		return http.StatusOK, out, err
	})
	route(mux, require, "GET /api/cars/{id}/shopping", func(_ http.ResponseWriter, r *http.Request, userID, carID int64) (int, any, error) {
		out, err := h.Store.Shopping(r.Context(), userID, carID)
		return http.StatusOK, out, err
	})
	route(mux, require, "DELETE /api/cars/{id}/shopping/done", func(_ http.ResponseWriter, r *http.Request, userID, carID int64) (int, any, error) {
		return http.StatusNoContent, nil, h.Store.ClearShopping(r.Context(), userID, carID)
	})
	crud(mux, require, "catalog", h.Store.SaveCatalogPart, h.Store.DeleteCatalogPart)
	crud(mux, require, "shopping", h.Store.SaveShopping, h.Store.DeleteShopping)
	crud(mux, require, "tires", func(ctx context.Context, userID, carID, id int64, in TireInput) (TireSet, error) {
		return h.Store.SaveTire(ctx, userID, carID, id, in, today())
	}, h.Store.DeleteTire)
	crud(mux, require, "equipment", h.Store.SaveEquipment, h.Store.DeleteEquipment)
	crud(mux, require, "valuations", h.Store.SaveValuation, h.Store.DeleteValuation)
}
