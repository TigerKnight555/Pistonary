package cars

import (
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/images"
)

const (
	maxUpload   = 10 << 20
	tooLargeMsg = "Das Bild ist zu groß (höchstens 10 MB)."
)

// uploadSlot: Es liegt immer nur ein hochgeladenes Bild im Speicher. Wie lange
// ein langsamer Upload den Platz hält, begrenzt das ReadTimeout des Servers.
var uploadSlot = make(chan struct{}, 1)

func (h *Handler) putImage(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	// Rechte vor dem Lesen und Verarbeiten prüfen.
	if err := h.Store.requireOwner(r.Context(), userID(r), id); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "image/jpeg" && ct != "image/png" {
		httpx.WriteError(w, http.StatusUnsupportedMediaType, "Nur JPEG- und PNG-Bilder werden unterstützt.")
		return
	}
	if r.ContentLength > maxUpload {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, tooLargeMsg)
		return
	}
	jpeg, err := readImage(w, r)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, tooLargeMsg)
		return
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	c, err := h.Store.SetImage(r.Context(), userID(r), id, jpeg)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

func readImage(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	select {
	case uploadSlot <- struct{}{}:
		defer func() { <-uploadSlot }()
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUpload))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, err
		}
		return nil, apperr.Invalid("Das Bild wurde nicht vollständig übertragen.")
	}
	return images.Process(data)
}

func (h *Handler) deleteImage(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	if err := h.Store.DeleteImage(r.Context(), userID(r), id); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getImage(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.WriteAppError(w, apperr.ErrNotFound)
		return
	}
	imageID, path, err := h.Store.Image(r.Context(), userID(r), id)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		err = apperr.ErrNotFound
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Nur die Adresse mit der aktuellen ID darf dauerhaft zwischengespeichert
	// werden: Ein neues Bild bekommt eine neue ID und damit eine neue Adresse.
	cache := "no-cache"
	if r.URL.Query().Get("v") == strconv.FormatInt(imageID, 10) {
		cache = "private, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", cache)
	http.ServeContent(w, r, "", time.Time{}, f)
}
