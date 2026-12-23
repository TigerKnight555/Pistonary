// Package feed liefert die Fälligkeiten eines Benutzers als Kalender-Abo
// (iCalendar). Wer die Adresse kennt, kann sie ohne Anmeldung lesen; vom Token
// liegt nur der SHA-256 vor. Preise, FIN, Kennzeichen und E-Mail stehen nie drin.
package feed

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/due"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

const perMinute = 30 // Abrufe je Adresse

type Handler struct {
	db     *sql.DB
	source *due.Source
	now    func() time.Time

	mu     sync.Mutex
	window time.Time
	hits   map[string]int
}

func New(db *sql.DB) *Handler {
	return &Handler{db: db, source: due.New(db), now: time.Now}
}

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// allow zählt nur Abrufe bekannter Adressen, der Speicher bleibt also klein.
func (h *Handler) allow(key string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if now := h.now(); now.Sub(h.window) >= time.Minute || h.hits == nil {
		h.window, h.hits = now, map[string]int{}
	}
	h.hits[key]++
	return h.hits[key] <= perMinute
}

// Routes registriert die Verwaltung unter /api/calendar und den Abruf unter
// /kalender/{token}.ics (ohne Anmeldung).
func (h *Handler) Routes(mux *http.ServeMux, require func(http.Handler) http.Handler) {
	mux.HandleFunc("GET /kalender/{file}", h.serve)
	handle := func(pattern string, f func(context.Context, int64) (int, any, error)) {
		mux.Handle(pattern, require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, _ := auth.UserFrom(r.Context())
			status, body, err := f(r.Context(), u.ID)
			if err != nil {
				httpx.WriteAppError(w, err)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			if body == nil {
				w.WriteHeader(status)
				return
			}
			httpx.WriteJSON(w, status, body)
		})))
	}
	handle("GET /api/calendar", func(ctx context.Context, userID int64) (int, any, error) {
		var created string
		err := h.db.QueryRowContext(ctx, `SELECT created_at FROM calendar_feeds WHERE user_id = ?`, userID).Scan(&created)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return http.StatusOK, map[string]any{"active": created != "", "createdAt": created}, err
	})
	// Legt eine neue Adresse an; eine alte gilt damit nicht mehr.
	handle("POST /api/calendar", func(ctx context.Context, userID int64) (int, any, error) {
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			return 0, nil, err
		}
		token := base64.RawURLEncoding.EncodeToString(b[:])
		_, err := h.db.ExecContext(ctx, `INSERT INTO calendar_feeds(user_id, token_hash) VALUES(?, ?)
			ON CONFLICT(user_id) DO UPDATE SET token_hash = excluded.token_hash, created_at = datetime('now')`,
			userID, hash(token))
		return http.StatusCreated, map[string]string{"token": token}, err
	})
	handle("DELETE /api/calendar", func(ctx context.Context, userID int64) (int, any, error) {
		_, err := h.db.ExecContext(ctx, `DELETE FROM calendar_feeds WHERE user_id = ?`, userID)
		return http.StatusNoContent, nil, err
	})
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Unbekannt, abgeschaltet und falsch geschrieben sehen gleich aus.
	notFound := func() { http.Error(w, "Nicht gefunden.", http.StatusNotFound) }
	token, ok := strings.CutSuffix(r.PathValue("file"), ".ics")
	if !ok || !tokenPattern.MatchString(token) {
		notFound()
		return
	}
	key := hash(token)
	var userID int64
	err := h.db.QueryRowContext(r.Context(), `SELECT f.user_id FROM calendar_feeds f JOIN users u ON u.id = f.user_id
		WHERE f.token_hash = ? AND u.must_change_password = 0`, key).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		notFound()
		return
	}
	if err == nil && !h.allow(key) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "Zu viele Abrufe.", http.StatusTooManyRequests)
		return
	}
	var entries []due.Entry
	if err == nil {
		entries, err = h.source.Collect(r.Context(), userID, h.now().Format(time.DateOnly))
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="pistonary.ics"`)
	_, _ = io.WriteString(w, render(entries, h.now()))
}
