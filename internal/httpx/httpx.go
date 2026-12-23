// Package httpx enthält gemeinsame HTTP-Helfer für alle Fachpakete.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

const maxBody = 1 << 20 // 1 MiB reicht für alle JSON-Anfragen

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func WriteError(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, map[string]string{"error": msg})
}

// WriteAppError bildet fachliche Fehler auf HTTP-Status ab. Unbekannte Fehler
// werden geloggt und nur allgemein gemeldet.
func WriteAppError(w http.ResponseWriter, err error) {
	var ve apperr.ValidationError
	var ce apperr.ConflictError
	switch {
	case errors.As(err, &ce):
		WriteError(w, http.StatusConflict, ce.Msg)
	case errors.As(err, &ve):
		WriteError(w, http.StatusBadRequest, ve.Msg)
	case errors.Is(err, apperr.ErrNotFound):
		WriteError(w, http.StatusNotFound, "Nicht gefunden.")
	case errors.Is(err, apperr.ErrForbidden):
		WriteError(w, http.StatusForbidden, "Keine Berechtigung.")
	default:
		log.Printf("interner Fehler: %v", err)
		WriteError(w, http.StatusInternalServerError, "Interner Fehler.")
	}
}

func DecodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return apperr.Invalid(fmt.Sprintf("Ungültige Anfrage: %v", err))
	}
	return nil
}

// JSONOnly lehnt schreibende Anfragen ohne JSON-Content-Type ab. Browser
// schicken solche Anfragen von fremden Seiten nicht ohne CORS-Preflight,
// das schützt zusammen mit SameSite=Lax vor CSRF. Nur beim Bild- und
// Beleg-Upload sind
// stattdessen auch image/jpeg und image/png erlaubt und beim Hochladen einer
// Sicherung application/zip: auch sie erzwingen einen Preflight (ohne gehen nur
// urlencoded, multipart und text/plain).
func JSONOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if !allowedType(r) {
				WriteError(w, http.StatusUnsupportedMediaType, "Content-Type muss application/json sein.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

var (
	imageUpload      = regexp.MustCompile(`^/api/cars/[^/]+/image$`)
	attachmentUpload = regexp.MustCompile(`^/api/(visits/[0-9]+/attachments|cars/[0-9]+/plates)$`)
)

const backupUpload = "/api/system/backup/restore/upload"

func allowedType(r *http.Request) bool {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "application/json") {
		return true
	}
	media, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	if r.Method == http.MethodPost && r.URL.Path == backupUpload {
		return media == "application/zip"
	}
	upload := r.Method == http.MethodPut && imageUpload.MatchString(r.URL.Path) ||
		r.Method == http.MethodPost && attachmentUpload.MatchString(r.URL.Path)
	return upload && (media == "image/jpeg" || media == "image/png")
}

// PathID liest einen positiven Integer-Pfadparameter wie {id}.
func PathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}

// Router ist, worauf die Fachpakete ihre Routen registrieren (*http.ServeMux).
type Router interface {
	Handle(pattern string, handler http.Handler)
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}
