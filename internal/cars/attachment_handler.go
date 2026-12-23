package cars

import (
	"net/http"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/images"
)

func (h *Handler) attachmentRoutes(mux httpx.Router, require func(http.Handler) http.Handler) {
	route := func(pattern string, f func(w http.ResponseWriter, r *http.Request, id int64)) {
		mux.Handle(pattern, require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := httpx.PathID(r, "id")
			if !ok {
				httpx.WriteAppError(w, apperr.ErrNotFound)
				return
			}
			f(w, r, id)
		})))
	}
	route("POST /api/visits/{id}/attachments", func(w http.ResponseWriter, r *http.Request, id int64) {
		sl, err := h.Store.visitSlot(r.Context(), userID(r), id, r.URL.Query().Get("kind"))
		h.receiveAttachment(w, r, sl, err)
	})
	route("POST /api/cars/{id}/plates", func(w http.ResponseWriter, r *http.Request, id int64) {
		err := h.Store.requireOwner(r.Context(), userID(r), id)
		h.receiveAttachment(w, r, slot{userID: userID(r), carID: id, kind: KindPlate}, err)
	})
	route("GET /api/cars/{id}/plates", func(w http.ResponseWriter, r *http.Request, id int64) {
		out, err := h.Store.Plates(r.Context(), userID(r), id)
		if err != nil {
			httpx.WriteAppError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, out)
	})
	route("GET /api/attachments/{id}", func(w http.ResponseWriter, r *http.Request, id int64) {
		_, _, _, name, err := h.Store.attachment(r.Context(), userID(r), id)
		if err != nil {
			httpx.WriteAppError(w, err)
			return
		}
		path, err := h.Store.Files.Path(name)
		if err != nil {
			httpx.WriteAppError(w, err)
			return
		}
		serveJPEG(w, r, path, name[:16])
	})
	route("DELETE /api/attachments/{id}", func(w http.ResponseWriter, r *http.Request, id int64) {
		if err := h.Store.DeleteAttachment(r.Context(), userID(r), id); err != nil {
			httpx.WriteAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// receiveAttachment: err stammt aus der Rechteprüfung; Ziel und Anzahl werden
// vor dem Lesen und noch einmal beim Eintragen geprüft.
func (h *Handler) receiveAttachment(w http.ResponseWriter, r *http.Request, sl slot, err error) {
	if err == nil {
		sl.key = r.URL.Query().Get("key")
		err = CheckKey(sl.key)
	}
	if err == nil {
		var replay bool
		if _, replay, err = sl.existing(r.Context(), h.Store.db); err == nil && !replay {
			err = sl.check(r.Context(), h.Store.db)
		}
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(uploadTime))
	_ = rc.SetWriteDeadline(time.Now().Add(uploadTime + 30*time.Second))
	jpeg, ok := receiveImage(w, r, images.ProcessReceipt)
	if !ok {
		return
	}
	a, err := h.Store.addAttachment(r.Context(), sl, jpeg)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, a)
}
