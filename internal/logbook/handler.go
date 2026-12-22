package logbook

import (
	"context"
	"net/http"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

type Handler struct{ Store *Store }

type handle = func(w http.ResponseWriter, r *http.Request, userID, id int64) (int, any, error)

func (h *Handler) Routes(mux *http.ServeMux, require func(http.Handler) http.Handler) {
	route := func(pattern string, f handle) {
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
	// Beide Bereiche haben dieselben vier Routen.
	s := h.Store
	route("GET /api/cars/{id}/events", listRoute(s.Events))
	route("POST /api/cars/{id}/events", writeRoute(http.StatusCreated, s.CreateEvent))
	route("PUT /api/events/{id}", writeRoute(http.StatusOK, s.UpdateEvent))
	route("DELETE /api/events/{id}", deleteRoute(s.DeleteEvent))
	route("GET /api/cars/{id}/expenses", listRoute(s.Expenses))
	route("POST /api/cars/{id}/expenses", writeRoute(http.StatusCreated, s.CreateExpense))
	route("PUT /api/expenses/{id}", writeRoute(http.StatusOK, s.UpdateExpense))
	route("DELETE /api/expenses/{id}", deleteRoute(s.DeleteExpense))
}

func listRoute[T any](f func(context.Context, int64, int64) ([]T, error)) handle {
	return func(_ http.ResponseWriter, r *http.Request, userID, carID int64) (int, any, error) {
		out, err := f(r.Context(), userID, carID)
		return http.StatusOK, out, err
	}
}

func writeRoute[In, Out any](status int, f func(context.Context, int64, int64, In) (Out, error)) handle {
	return func(w http.ResponseWriter, r *http.Request, userID, id int64) (int, any, error) {
		var in In
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return 0, nil, err
		}
		out, err := f(r.Context(), userID, id, in)
		return status, out, err
	}
}

func deleteRoute(f func(context.Context, int64, int64) error) handle {
	return func(_ http.ResponseWriter, r *http.Request, userID, id int64) (int, any, error) {
		return http.StatusNoContent, nil, f(r.Context(), userID, id)
	}
}
