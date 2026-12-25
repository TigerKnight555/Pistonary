package auth

// Das eigene Konto: Einstellungen, Name, E-Mail, Passwort, Sitzungen, Löschen.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/prefs"
)

// DeleteConfirm muss beim Löschen des eigenen Kontos eingetippt werden.
const DeleteConfirm = "LÖSCHEN"

var errWrongPassword = apperr.Invalid("Das aktuelle Passwort ist falsch.")

func (h *Handler) accountRoutes(mux httpx.Router) {
	mux.Handle("PATCH /api/settings", h.Require(http.HandlerFunc(h.patchSettings)))
	mux.Handle("PATCH /api/account", h.Require(http.HandlerFunc(h.patchAccount)))
	// Auch mit vorläufigem Passwort erreichbar.
	mux.Handle("PUT /api/account/password", h.session(http.HandlerFunc(h.changePassword)))
	mux.Handle("POST /api/account/logout-others", h.Require(http.HandlerFunc(h.logoutOthers)))
	mux.Handle("DELETE /api/account", h.Require(http.HandlerFunc(h.deleteAccount)))
	mux.Handle("GET /api/account/sharing", h.Require(http.HandlerFunc(h.sharing)))
}

// sharing nennt für die Rückfrage vor dem Löschen, wie viele Personen die
// eigenen Fahrzeuge mitbenutzen.
func (h *Handler) sharing(w http.ResponseWriter, r *http.Request) {
	u, _ := current(r)
	var people int
	err := h.Store.db.QueryRowContext(r.Context(), `SELECT COUNT(DISTINCT s.user_id) FROM car_shares s
		JOIN cars c ON c.id = s.car_id WHERE c.owner_id = ?`, u.ID).Scan(&people)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int{"people": people})
}

func current(r *http.Request) (User, string) {
	u, _ := UserFrom(r.Context())
	token, _ := r.Context().Value(tokenKey{}).(string)
	return u, token
}

// checkPassword prüft das Passwort mit der Anmeldebremse und liefert den Hash.
// Die Verbindung ist beim Rechnen schon wieder frei.
func (h *Handler) checkPassword(w http.ResponseWriter, r *http.Request, userID int64, password string) (hash string, key string, ok bool) {
	key = h.limitKey(r, "account", strconv.FormatInt(userID, 10))
	if !h.allow(w, &h.limit, key, maxAttempts) {
		return "", "", false
	}
	err := h.Store.db.QueryRowContext(r.Context(), `SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&hash)
	if err != nil {
		httpx.WriteAppError(w, err)
		return "", "", false
	}
	if err := h.Store.compare(r.Context(), hash, password); err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			err = errWrongPassword
		}
		httpx.WriteAppError(w, err)
		return "", "", false
	}
	return hash, key, true
}

func (h *Handler) patchSettings(w http.ResponseWriter, r *http.Request) {
	u, _ := current(r)
	var patch map[string]json.RawMessage
	if err := httpx.DecodeJSON(w, r, &patch); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	// Das Fahrzeug vor der Transaktion prüfen: es gibt nur eine Verbindung.
	var carID int64
	if json.Unmarshal(patch["selectedCarId"], &carID) == nil && carID > 0 && h.CarAccess != nil {
		if err := h.CarAccess(r.Context(), u.ID, carID); err != nil {
			httpx.WriteAppError(w, err)
			return
		}
	}
	set, err := h.Store.SaveSettings(r.Context(), u.ID, patch)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, set)
}

// SaveSettings übernimmt die genannten Einstellungen.
func (s *Store) SaveSettings(ctx context.Context, userID int64, patch map[string]json.RawMessage) (prefs.Settings, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return prefs.Settings{}, err
	}
	defer tx.Rollback()
	set, err := prefs.Save(ctx, tx, userID, patch)
	if err != nil {
		return prefs.Settings{}, err
	}
	return set, tx.Commit()
}

func (h *Handler) patchAccount(w http.ResponseWriter, r *http.Request) {
	u, _ := current(r)
	var in struct {
		Name            *string `json:"name"`
		Email           *string `json:"email"`
		CurrentPassword string  `json:"currentPassword"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	name, email := u.Name, u.Email
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
	}
	if in.Email != nil {
		email = normalizeEmail(*in.Email)
	}
	if err := checkName(name); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	// Nur Genanntes schreiben, sonst gingen gleichzeitige Änderungen verloren.
	var newName, newEmail *string
	if in.Name != nil {
		newName = &name
	}
	var hash, key string
	if email != u.Email {
		newEmail = &email
		if err := checkEmail(email); err != nil {
			httpx.WriteAppError(w, err)
			return
		}
		var ok bool
		if hash, key, ok = h.checkPassword(w, r, u.ID, in.CurrentPassword); !ok {
			return
		}
	}
	err := h.Store.db.QueryRowContext(r.Context(),
		`UPDATE users SET name = COALESCE(?, name), email = COALESCE(?, email)
		 WHERE id = ? AND (? = '' OR password_hash = ?) RETURNING name, email`,
		newName, newEmail, u.ID, hash, hash).Scan(&u.Name, &u.Email)
	switch {
	case errors.Is(err, sql.ErrNoRows): // inzwischen gelöscht oder Passwort geändert
		if hash != "" {
			httpx.WriteAppError(w, errWrongPassword)
		} else {
			httpx.WriteAppError(w, apperr.ErrNotFound)
		}
		return
	case err != nil && strings.Contains(err.Error(), "UNIQUE"):
		// Der Versuch bleibt gezählt: so lassen sich keine Adressen durchprobieren.
		httpx.WriteError(w, http.StatusConflict, ErrEmailTaken.Error())
		return
	case err != nil:
		httpx.WriteAppError(w, err)
		return
	}
	if key != "" {
		h.limit.reset(key)
	}
	h.writeMe(w, r, u, http.StatusOK)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	u, token := current(r)
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	old, key, ok := h.checkPassword(w, r, u.ID, in.CurrentPassword)
	if !ok {
		return
	}
	h.limit.reset(key)
	if in.NewPassword == in.CurrentPassword {
		httpx.WriteAppError(w, apperr.Invalid("Das neue Passwort muss sich vom alten unterscheiden."))
		return
	}
	hash, err := h.Store.hashPassword(r.Context(), in.NewPassword)
	if err == nil {
		err = h.Store.replacePassword(r.Context(), u.ID, old, hash, token)
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	u.MustChangePassword = false
	h.writeMe(w, r, u, http.StatusOK)
}

// replacePassword beendet alle Sitzungen außer der mit keep.
func (s *Store) replacePassword(ctx context.Context, userID int64, old, hash, keep string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, must_change_password = 0, reset_requested_at = NULL
		WHERE id = ? AND password_hash = ?`, hash, userID, old)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(errWrongPassword, err)
	}
	if err := endSessions(ctx, tx, userID, keep); err != nil {
		return err
	}
	if err := revokeFeed(ctx, tx, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// endSessions beendet die Sitzungen des Benutzers; keep ("" = keine) bleibt.
func endSessions(ctx context.Context, q prefs.Queryer, userID int64, keep string) error {
	_, err := q.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, hashToken(keep))
	return err
}

// revokeFeed macht mit einem neuen Passwort auch die Kalender-Adresse ungültig.
func revokeFeed(ctx context.Context, q prefs.Queryer, userID int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM calendar_feeds WHERE user_id = ?`, userID)
	return err
}

func (h *Handler) logoutOthers(w http.ResponseWriter, r *http.Request) {
	u, token := current(r)
	if err := endSessions(r.Context(), h.Store.db, u.ID, token); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteAccount(w http.ResponseWriter, r *http.Request) {
	u, _ := current(r)
	var in struct {
		Password string `json:"password"`
		Confirm  string `json:"confirm"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	if in.Confirm != DeleteConfirm {
		httpx.WriteAppError(w, apperr.Invalid("Bitte zur Bestätigung "+DeleteConfirm+" eintippen."))
		return
	}
	hash, key, ok := h.checkPassword(w, r, u.ID, in.Password)
	if !ok {
		return
	}
	h.limit.reset(key)
	err := h.Store.deleteUser(r.Context(), u.ID, func(tx *sql.Tx) error {
		var same bool
		err := tx.QueryRowContext(r.Context(), `SELECT password_hash = ? FROM users WHERE id = ?`, hash, u.ID).Scan(&same)
		if err != nil || !same {
			return errors.Join(errWrongPassword, err)
		}
		return nil
	})
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	http.SetCookie(w, h.cookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}
