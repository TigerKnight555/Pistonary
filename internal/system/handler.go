// Package system stellt Version und Selbst-Update über HTTP bereit.
package system

import (
	"errors"
	"log"
	"net/http"

	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/selfupdate"
)

type Handler struct {
	Version string
	Updater *selfupdate.Updater // nil = nur Versionsanzeige
}

func (h *Handler) Routes(mux *http.ServeMux, require, requireAdmin func(http.Handler) http.Handler) {
	mux.Handle("GET /api/system/version", require(http.HandlerFunc(h.version)))
	if h.Updater == nil {
		return
	}
	mux.Handle("GET /api/system/update", requireAdmin(http.HandlerFunc(h.status)))
	mux.Handle("POST /api/system/update/check", requireAdmin(http.HandlerFunc(h.check)))
	mux.Handle("POST /api/system/update", requireAdmin(http.HandlerFunc(h.apply)))
}

func (h *Handler) version(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"version": h.Version})
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, h.Updater.Status())
}

// check: ein GitHub-Fehler ist kein Fehler der Anfrage; er steht im Status.
func (h *Handler) check(w http.ResponseWriter, r *http.Request) {
	_ = h.Updater.Checker.Check(r.Context())
	httpx.WriteJSON(w, http.StatusOK, h.Updater.Status())
}

func (h *Handler) apply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tag string `json:"tag"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	err := h.Updater.Apply(body.Tag)
	if errors.Is(err, selfupdate.ErrNotConfigured) {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	if errors.Is(err, selfupdate.ErrBackupFailed) {
		log.Printf("Selbst-Update: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "Sicherung vor dem Update fehlgeschlagen – Update nicht gestartet.")
		return
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, h.Updater.Status())
}
