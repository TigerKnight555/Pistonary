package cars

import (
	"net/http"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

type Handler struct{ Store *Store }

func (h *Handler) Routes(mux *http.ServeMux, require func(http.Handler) http.Handler) {
	mux.Handle("GET /api/cars", require(http.HandlerFunc(h.list)))
	mux.Handle("GET /api/cars/options", require(http.HandlerFunc(h.options)))
	mux.Handle("POST /api/cars", require(http.HandlerFunc(h.create)))
	mux.Handle("GET /api/cars/{id}", require(http.HandlerFunc(h.get)))
	mux.Handle("PUT /api/cars/{id}", require(http.HandlerFunc(h.update)))
	mux.Handle("DELETE /api/cars/{id}", require(http.HandlerFunc(h.remove)))
	mux.Handle("GET /api/cars/{id}/image", require(http.HandlerFunc(h.getImage)))
	mux.Handle("PUT /api/cars/{id}/image", require(http.HandlerFunc(h.putImage)))
	mux.Handle("DELETE /api/cars/{id}/image", require(http.HandlerFunc(h.deleteImage)))
}

func userID(r *http.Request) int64 {
	u, _ := auth.UserFrom(r.Context())
	return u.ID
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	cars, err := h.Store.List(r.Context(), userID(r))
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cars)
}

func (h *Handler) options(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string][]string{"fuels": Fuels, "transmissions": Transmissions})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	c, err := h.Store.Create(r.Context(), userID(r), in)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	c, err := h.Store.Get(r.Context(), userID(r), id)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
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
	c, err := h.Store.Update(r.Context(), userID(r), id, in)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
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
