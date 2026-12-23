package cars

import (
	"net/http"
	"strconv"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

// maxShareAttempts je Benutzer in 15 Minuten: Die Antwort verrät, ob es zu einer
// Adresse ein Konto gibt.
const maxShareAttempts = 10

func (h *Handler) shareRoutes(mux httpx.Router, require func(http.Handler) http.Handler) {
	var limit auth.Limiter
	route := func(pattern string, f func(w http.ResponseWriter, r *http.Request, carID int64) error) {
		mux.Handle(pattern, require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := httpx.PathID(r, "id")
			if !ok {
				httpx.WriteAppError(w, apperr.ErrNotFound)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			if err := f(w, r, id); err != nil {
				httpx.WriteAppError(w, err)
			}
		})))
	}
	route("GET /api/cars/{id}/shares", func(w http.ResponseWriter, r *http.Request, carID int64) error {
		out, err := h.Store.Shares(r.Context(), userID(r), carID)
		if err == nil {
			httpx.WriteJSON(w, http.StatusOK, out)
		}
		return err
	})
	route("POST /api/cars/{id}/shares", func(w http.ResponseWriter, r *http.Request, carID int64) error {
		var in struct {
			Email string `json:"email"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		limited := false
		sh, err := h.Store.AddShare(r.Context(), userID(r), carID, in.Email, func() error {
			if !limit.Take(strconv.FormatInt(userID(r), 10), maxShareAttempts, time.Now()) {
				limited = true
				return apperr.ErrForbidden
			}
			return nil
		})
		if limited {
			httpx.WriteError(w, http.StatusTooManyRequests, "Zu viele Versuche. Bitte in 15 Minuten erneut versuchen.")
			return nil
		}
		if err == nil {
			httpx.WriteJSON(w, http.StatusCreated, sh)
		}
		return err
	})
	route("DELETE /api/cars/{id}/shares/{userId}", func(w http.ResponseWriter, r *http.Request, carID int64) error {
		member, ok := httpx.PathID(r, "userId")
		if !ok {
			return apperr.ErrNotFound
		}
		err := h.Store.RemoveShare(r.Context(), userID(r), carID, member)
		if err == nil {
			w.WriteHeader(http.StatusNoContent)
		}
		return err
	})
}
