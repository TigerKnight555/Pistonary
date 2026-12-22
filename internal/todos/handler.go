package todos

import (
	"net/http"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

type Handler struct{ Store *Store }

func (h *Handler) Routes(mux *http.ServeMux, require func(http.Handler) http.Handler) {
	route := func(pattern string, f func(w http.ResponseWriter, r *http.Request, userID, id int64) (int, any, error)) {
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
	route("GET /api/cars/{id}/todos", func(_ http.ResponseWriter, r *http.Request, userID, carID int64) (int, any, error) {
		out, err := h.Store.List(r.Context(), userID, carID)
		return http.StatusOK, out, err
	})
	route("POST /api/cars/{id}/todos", func(w http.ResponseWriter, r *http.Request, userID, carID int64) (int, any, error) {
		var in Input
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return 0, nil, err
		}
		t, err := h.Store.Create(r.Context(), userID, carID, in)
		return http.StatusCreated, t, err
	})
	route("PUT /api/todos/{id}", func(w http.ResponseWriter, r *http.Request, userID, id int64) (int, any, error) {
		var in Input
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return 0, nil, err
		}
		t, err := h.Store.Update(r.Context(), userID, id, in)
		return http.StatusOK, t, err
	})
	route("DELETE /api/todos/{id}", func(_ http.ResponseWriter, r *http.Request, userID, id int64) (int, any, error) {
		return http.StatusNoContent, nil, h.Store.Delete(r.Context(), userID, id)
	})
}
