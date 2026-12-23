package backup

import (
	"context"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

// UploadPath ist der einzige Pfad, der application/zip annimmt (httpx.JSONOnly).
const UploadPath = "/api/system/backup/restore/upload"

// idle: so lange darf eine Übertragung stocken. Die festen Zeitlimits des
// Servers gelten für große Dateien nicht.
const idle = 2 * time.Minute

type Handler struct{ Service *Service }

func (h *Handler) Routes(mux *http.ServeMux, requireAdmin func(http.Handler) http.Handler) {
	handle := func(pattern string, f http.HandlerFunc) { mux.Handle(pattern, requireAdmin(f)) }
	handle("GET /api/system/backup", h.status)
	handle("PUT /api/system/backup/settings", h.settings)
	handle("POST /api/system/backup/run", h.run)
	handle("GET /api/system/backup/files/{name}", h.download)
	handle("DELETE /api/system/backup/files/{name}", h.delete)
	handle("POST "+UploadPath, h.upload)
	handle("POST /api/system/backup/restore/check", h.check)
	handle("POST /api/system/backup/restore/confirm", h.confirm)
	handle("POST /api/system/backup/restore/cancel", h.cancel)
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	st, err := h.Service.Status(r.Context())
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) settings(w http.ResponseWriter, r *http.Request) {
	var set Settings
	if err := httpx.DecodeJSON(w, r, &set); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	if err := h.Service.SaveSettings(r.Context(), set); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	h.status(w, r)
}

// deadlines verlängert die Fristen dieser Anfrage; in Tests ohne Wirkung.
func deadlines(w http.ResponseWriter, read, write time.Time) {
	c := http.NewResponseController(w)
	_ = c.SetReadDeadline(read)
	_ = c.SetWriteDeadline(write)
}

// run antwortet erst nach der Sicherung. Ein Fehlschlag steht im Status.
func (h *Handler) run(w http.ResponseWriter, r *http.Request) {
	deadlines(w, time.Time{}, time.Time{})
	// Ein geschlossener Browser-Tab bricht die Sicherung nicht ab.
	err := h.Service.Run(h.Service.ctx)
	if errors.Is(err, ErrBusy) {
		httpx.WriteAppError(w, err)
		return
	}
	h.status(w, r)
}

type idleWriter struct{ w http.ResponseWriter }

func (i idleWriter) Write(p []byte) (int, error) {
	_ = http.NewResponseController(i.w).SetWriteDeadline(time.Now().Add(idle))
	return i.w.Write(p)
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	path, err := h.Service.path(name)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if _, err := io.Copy(idleWriter{w}, f); err != nil {
		log.Printf("Sicherung %s herunterladen: %v", name, err)
	}
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.Service.Delete(r.PathValue("name")); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type idleReader struct {
	w http.ResponseWriter
	r io.Reader
}

func (i idleReader) Read(p []byte) (int, error) {
	_ = http.NewResponseController(i.w).SetReadDeadline(time.Now().Add(idle))
	return i.r.Read(p)
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/zip" {
		httpx.WriteError(w, http.StatusUnsupportedMediaType, "Content-Type muss application/zip sein.")
		return
	}
	tooLarge := func() {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "Die Datei ist größer als 2 GB. Bitte per Kommandozeile wiederherstellen (siehe README).")
	}
	if r.ContentLength > MaxUpload {
		tooLarge()
		return
	}
	end, err := h.Service.beginUpload(r.ContentLength)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	defer end()
	deadlines(w, time.Now().Add(idle), time.Time{})
	path, err := h.Service.SaveUpload(h.Service.ctx, idleReader{w, http.MaxBytesReader(w, r.Body, MaxUpload)})
	var max *http.MaxBytesError
	if errors.As(err, &max) {
		tooLarge()
		return
	}
	if err != nil {
		log.Printf("Sicherung hochladen: %v", err)
		httpx.WriteError(w, http.StatusInternalServerError, "Hochladen fehlgeschlagen: "+publicError(err))
		return
	}
	defer os.Remove(path)
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
	h.answer(w, func(ctx context.Context) (Staged, error) { return h.Service.CheckFile(ctx, path) }, r)
}

func (h *Handler) check(w http.ResponseWriter, r *http.Request) {
	var body struct {
		File string `json:"file"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	deadlines(w, time.Time{}, time.Time{})
	h.answer(w, func(ctx context.Context) (Staged, error) { return h.Service.Check(ctx, body.File) }, r)
}

func (h *Handler) answer(w http.ResponseWriter, check func(context.Context) (Staged, error), r *http.Request) {
	// Endet mit der Anfrage, spätestens aber beim Herunterfahren.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer context.AfterFunc(h.Service.ctx, cancel)()
	st, err := check(ctx)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) confirm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token   string `json:"token"`
		Confirm string `json:"confirm"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	deadlines(w, time.Time{}, time.Time{})
	if err := h.Service.Confirm(h.Service.ctx, body.Token, body.Confirm); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	if err := h.Service.Cancel(body.Token); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
