package cars

import (
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/images"
)

const (
	maxUpload   = 10 << 20
	tooLargeMsg = "Das Bild ist zu groß (höchstens 10 MB)."
)

// bodySlots: Höchstens zwei hochgeladene Bilder liegen gleichzeitig im
// Speicher; dekodiert wird ohnehin nur eines (images.Process).
var bodySlots = make(chan struct{}, 2)

var slotWait = 10 * time.Second

// uploadTime ersetzt für den Upload die kurzen Fristen des Servers, damit auch
// langsame Mobilfunkverbindungen durchkommen.
const uploadTime = 2 * time.Minute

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
	// Nicht jeder ResponseWriter kann das (Tests); dann gelten die alten Fristen.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(uploadTime))
	_ = rc.SetWriteDeadline(time.Now().Add(uploadTime + 30*time.Second))
	jpeg, ok := readImage(w, r)
	if !ok {
		return
	}
	c, err := h.Store.SetImage(r.Context(), userID(r), id, jpeg)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

// readImage liest und verarbeitet das Bild; ok=false heißt, die Antwort ist
// bereits geschrieben.
func readImage(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	wait := time.NewTimer(slotWait)
	defer wait.Stop()
	select {
	case bodySlots <- struct{}{}:
		defer func() { <-bodySlots }()
	case <-wait.C:
		httpx.WriteError(w, http.StatusServiceUnavailable,
			"Gerade wird ein anderes Bild verarbeitet. Bitte gleich noch einmal versuchen.")
		return nil, false
	case <-r.Context().Done():
		return nil, false
	}
	data, err := readBody(w, r)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, tooLargeMsg)
		return nil, false
	}
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Das Bild wurde nicht vollständig übertragen.")
		return nil, false
	}
	out, err := images.Process(data)
	if err != nil {
		httpx.WriteAppError(w, err)
		return nil, false
	}
	return out, true
}

// readBody liest höchstens maxUpload Bytes, bei bekannter Länge ohne
// Umkopieren. Die Länge hat putImage bereits begrenzt.
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	body := http.MaxBytesReader(w, r.Body, maxUpload)
	if r.ContentLength < 0 {
		return io.ReadAll(body)
	}
	data := make([]byte, r.ContentLength)
	_, err := io.ReadFull(body, data)
	return data, err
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
	version, path, err := h.Store.Image(r.Context(), userID(r), id)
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
	// Nur die Adresse mit der aktuellen Version darf dauerhaft zwischengespeichert
	// werden: Ein neues Bild bekommt eine neue Version und damit eine neue Adresse.
	cache := "no-cache"
	if r.URL.Query().Get("v") == version {
		cache = "private, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", cache)
	http.ServeContent(w, r, "", time.Time{}, f)
}
