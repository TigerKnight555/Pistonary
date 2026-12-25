package auth

// Benutzerverwaltung (nur Admins). Jede Änderung prüft in ihrer Transaktion,
// dass der Handelnde noch Admin ist und mindestens ein Admin bleibt.

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

var errLastAdmin = apperr.Conflict("Das ist der letzte Admin mit endgültigem Passwort. Bitte zuerst einen weiteren Admin ernennen, der sein Passwort selbst gesetzt hat.")

// Account ist ein Benutzer in der Verwaltung (ohne Passwort-Hash).
type Account struct {
	User
	CreatedAt string `json:"createdAt"`
	Cars      int    `json:"cars"`
	// SharedWith: Personen, mit denen eigene Fahrzeuge geteilt sind.
	SharedWith int `json:"sharedWith"`
	// ResetRequested: hat „Passwort vergessen“ benutzt und wartet auf einen Admin.
	ResetRequested bool `json:"resetRequested"`
}

// Registration ist der Stand des Schalters. Locked: per Umgebungsvariable geschlossen.
type Registration struct {
	Open   bool `json:"open"`
	Locked bool `json:"locked"`
}

func (s *Store) Accounts(ctx context.Context) ([]Account, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT u.id, u.name, u.email, u.is_admin, u.must_change_password, u.created_at,
		(SELECT COUNT(*) FROM cars WHERE owner_id = u.id),
		(SELECT COUNT(DISTINCT s.user_id) FROM car_shares s JOIN cars c ON c.id = s.car_id WHERE c.owner_id = u.id),
		u.reset_requested_at IS NOT NULL
		FROM users u ORDER BY u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Name, &a.Email, &a.IsAdmin, &a.MustChangePassword, &a.CreatedAt, &a.Cars, &a.SharedWith, &a.ResetRequested); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) registrationOpen(ctx context.Context) (open bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT `+signupOpen).Scan(&open)
	return open, err
}

func (s *Store) SetRegistration(ctx context.Context, actor int64, open bool) error {
	return s.inAdminTx(ctx, actor, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO app_settings(key, value) VALUES('registration.open', ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, strconv.FormatBool(open))
		return err
	})
}

// CreateUser legt für einen Admin ein Konto mit vorläufigem Passwort an.
func (s *Store) CreateUser(ctx context.Context, actor int64, name, email, password string) (User, error) {
	u, hash, err := s.prepare(ctx, name, email, password)
	if err != nil {
		return User{}, err
	}
	u.MustChangePassword = true
	err = s.inAdminTx(ctx, actor, func(tx *sql.Tx) error {
		u, err = insert(ctx, tx, u, hash, "1")
		return err
	})
	if err != nil {
		return User{}, err
	}
	return u, nil
}

// inAdminTx führt f aus, wenn actor dann noch Admin ist.
func (s *Store) inAdminTx(ctx context.Context, actor int64, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var admin bool
	err = tx.QueryRowContext(ctx, `SELECT is_admin FROM users WHERE id = ?`, actor).Scan(&admin)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !admin {
		return apperr.ErrForbidden
	}
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// keepsAdmin lehnt ab, wenn id Admin ist und kein anderer Admin ein
// endgültiges Passwort hat (ein vorläufiges kennt auch, wer es vergeben hat,
// und vielleicht meldet sich damit nie jemand an). Unbekannte id: nicht gefunden.
func keepsAdmin(ctx context.Context, tx *sql.Tx, id int64) error {
	var last bool
	err := tx.QueryRowContext(ctx, `SELECT is_admin AND NOT EXISTS(SELECT 1 FROM users
		WHERE is_admin AND must_change_password = 0 AND id <> u.id)
		FROM users u WHERE id = ?`, id).Scan(&last)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.ErrNotFound
	}
	if err == nil && last {
		return errLastAdmin
	}
	return err
}

func (s *Store) SetAdmin(ctx context.Context, actor, id int64, admin bool) error {
	return s.inAdminTx(ctx, actor, func(tx *sql.Tx) error {
		if !admin {
			if err := keepsAdmin(ctx, tx, id); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, `UPDATE users SET is_admin = ? WHERE id = ?`, admin, id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(apperr.ErrNotFound, err)
		}
		return nil
	})
}

// SetTempPassword setzt ein vorläufiges Passwort und beendet alle Sitzungen.
func (s *Store) SetTempPassword(ctx context.Context, actor, id int64, password string) error {
	hash, err := s.hashPassword(ctx, password) // vor der Transaktion: bcrypt dauert
	if err != nil {
		return err
	}
	return s.inAdminTx(ctx, actor, func(tx *sql.Tx) error {
		if err := keepsAdmin(ctx, tx, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, must_change_password = 1, reset_requested_at = NULL WHERE id = ?`, hash, id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(apperr.ErrNotFound, err)
		}
		if err := revokeFeed(ctx, tx, id); err != nil {
			return err
		}
		return endSessions(ctx, tx, id, "")
	})
}

// removeUser löscht Benutzer samt Fahrzeugen in tx; cleanup läuft nach dem Commit.
func (s *Store) removeUser(ctx context.Context, tx *sql.Tx, id int64) (cleanup func(), err error) {
	if err := keepsAdmin(ctx, tx, id); err != nil {
		return nil, err
	}
	cleanup = func() {}
	if s.DeleteData != nil {
		if cleanup, err = s.DeleteData(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	// Ein erneuter v1-Import legt das Konto nicht wieder an; neue Benutzer mit
	// derselben ID erben nichts.
	for _, q := range []string{
		`UPDATE import_map SET new_id = 0 WHERE kind = 'user' AND new_id = ?`,
		`DELETE FROM import_map WHERE kind = 'maint_type:' || ?`,
		`DELETE FROM users WHERE id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return nil, err
		}
	}
	return cleanup, nil
}

// deleteUser löscht das eigene Konto, wenn check in der Transaktion zustimmt.
func (s *Store) deleteUser(ctx context.Context, id int64, check func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := check(tx); err != nil {
		return err
	}
	cleanup, err := s.removeUser(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	cleanup()
	return nil
}

// DeleteByAdmin verlangt als Bestätigung die E-Mail des Kontos.
func (s *Store) DeleteByAdmin(ctx context.Context, actor, id int64, confirm string) error {
	cleanup := func() {}
	err := s.inAdminTx(ctx, actor, func(tx *sql.Tx) error {
		var email string
		err := tx.QueryRowContext(ctx, `SELECT email FROM users WHERE id = ?`, id).Scan(&email)
		if errors.Is(err, sql.ErrNoRows) {
			return apperr.ErrNotFound
		}
		if err != nil {
			return err
		}
		if normalizeEmail(confirm) != normalizeEmail(email) {
			return apperr.Invalid("Zur Bestätigung bitte die E-Mail des Kontos eintippen.")
		}
		cleanup, err = s.removeUser(ctx, tx, id)
		return err
	})
	if err != nil {
		return err
	}
	cleanup()
	return nil
}

func (h *Handler) adminRoutes(mux httpx.Router) {
	handle := func(pattern string, f func(http.ResponseWriter, *http.Request) error) {
		mux.Handle(pattern, h.RequireAdmin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			err := f(w, r)
			switch {
			case errors.Is(err, ErrEmailTaken):
				httpx.WriteError(w, http.StatusConflict, err.Error())
			case err != nil:
				httpx.WriteAppError(w, err)
			}
		})))
	}
	handle("GET /api/system/users", h.listUsers)
	handle("POST /api/system/users", h.createUser)
	handle("PATCH /api/system/users/{id}", h.setAdmin)
	handle("PUT /api/system/users/{id}/password", h.resetPassword)
	handle("DELETE /api/system/users/{id}", h.removeAccount)
	handle("PUT /api/system/registration", h.setRegistration)
}

// otherUser liest {id}; das eigene Konto wird unter „Einstellungen“ verwaltet.
func otherUser(r *http.Request) (actor, id int64, err error) {
	u, _ := UserFrom(r.Context())
	id, ok := httpx.PathID(r, "id")
	if !ok {
		return 0, 0, apperr.ErrNotFound
	}
	if id == u.ID {
		return 0, 0, apperr.Invalid("Das eigene Konto wird unter „Einstellungen“ verwaltet.")
	}
	return u.ID, id, nil
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) error {
	users, err := h.Store.Accounts(r.Context())
	if err != nil {
		return err
	}
	open, err := h.Store.registrationOpen(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"users": users, "registration": Registration{Open: h.AllowSignup && open, Locked: !h.AllowSignup}})
	return nil
}

// createUser geht auch bei geschlossener Registrierung. Das Passwort ist vorläufig.
func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) error {
	var c credentials
	if err := httpx.DecodeJSON(w, r, &c); err != nil {
		return err
	}
	actor, _ := UserFrom(r.Context())
	u, err := h.Store.CreateUser(r.Context(), actor.ID, c.Name, c.Email, c.Password)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, u)
	return nil
}

// setAdmin darf auch das eigene Konto herabstufen, solange ein Admin bleibt.
func (h *Handler) setAdmin(w http.ResponseWriter, r *http.Request) error {
	u, _ := UserFrom(r.Context())
	id, ok := httpx.PathID(r, "id")
	if !ok {
		return apperr.ErrNotFound
	}
	var in struct {
		IsAdmin *bool `json:"isAdmin"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.IsAdmin == nil {
		return apperr.Invalid("isAdmin fehlt.")
	}
	if err := h.Store.SetAdmin(r.Context(), u.ID, id, *in.IsAdmin); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) error {
	actor, id, err := otherUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := h.Store.SetTempPassword(r.Context(), actor, id, in.Password); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) removeAccount(w http.ResponseWriter, r *http.Request) error {
	actor, id, err := otherUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Confirm string `json:"confirm"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := h.Store.DeleteByAdmin(r.Context(), actor, id, in.Confirm); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) setRegistration(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Open *bool `json:"open"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Open == nil {
		return apperr.Invalid("open fehlt.")
	}
	if *in.Open && !h.AllowSignup {
		return apperr.Conflict("Die Registrierung ist per PISTONARY_ALLOW_SIGNUP gesperrt.")
	}
	actor, _ := UserFrom(r.Context())
	if err := h.Store.SetRegistration(r.Context(), actor.ID, *in.Open); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
