// Package auth verwaltet Benutzer, Passwörter und Sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

const (
	MinPasswordLen = 8
	SessionTTL     = 30 * 24 * time.Hour
)

var (
	ErrEmailTaken         = errors.New("Diese E-Mail ist schon registriert.")
	ErrInvalidCredentials = errors.New("E-Mail oder Passwort ist falsch.")
	ErrNoSession          = errors.New("keine gültige Sitzung")
	ErrSignupClosed       = errors.New("Die Registrierung ist deaktiviert.")
)

type User struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	IsAdmin bool   `json:"isAdmin"`
	// MustChangePassword: ein Admin hat ein vorläufiges Passwort gesetzt. Bis
	// zur Änderung sind alle anderen Routen gesperrt.
	MustChangePassword bool `json:"mustChangePassword"`
}

type Store struct {
	db   *sql.DB
	now  func() time.Time
	cost int
	// DeleteData entfernt in tx die Daten eines Benutzers (Fahrzeuge); cleanup
	// läuft nach dem Commit.
	DeleteData func(ctx context.Context, tx *sql.Tx, userID int64) (cleanup func(), err error)
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db, now: time.Now, cost: bcrypt.DefaultCost}
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// checkName, checkEmail und hashPassword gelten für alle Wege, auf denen diese
// Angaben entstehen oder sich ändern.
func checkName(name string) error {
	if name == "" {
		return apperr.Invalid("Bitte einen Namen angeben.")
	}
	return nil
}

func checkEmail(email string) error {
	if !strings.Contains(email, "@") {
		return apperr.Invalid("Bitte eine gültige E-Mail angeben.")
	}
	return nil
}

func (s *Store) hashPassword(password string) (string, error) {
	if len(password) < MinPasswordLen {
		return "", apperr.Invalid(fmt.Sprintf("Das Passwort braucht mindestens %d Zeichen.", MinPasswordLen))
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return "", apperr.Invalid("Das Passwort darf höchstens 72 Zeichen haben.")
	}
	return string(hash), err
}

// signupOpen: der Schalter der Benutzerverwaltung (ohne Eintrag offen).
const signupOpen = `COALESCE((SELECT value FROM app_settings WHERE key = 'registration.open'), 'true') <> 'false'`

// Register legt ein Konto ohne Rücksicht auf den Registrierungsschalter an.
func (s *Store) Register(ctx context.Context, name, email, password string) (User, error) {
	return s.insert(ctx, name, email, password, "1", false)
}

// SignUp ist die Registrierung über die Anmeldeseite. Der erste Benutzer darf
// immer; sonst muss die Konfiguration (allowed) und der Schalter offen sein.
func (s *Store) SignUp(ctx context.Context, name, email, password string, allowed bool) (User, error) {
	cond := "(SELECT COUNT(*) = 0 FROM users)"
	if allowed {
		cond += " OR " + signupOpen
	}
	return s.insert(ctx, name, email, password, cond, false)
}

// SignupOpen meldet, ob sich gerade jemand registrieren kann.
func (s *Store) SignupOpen(ctx context.Context, allowed bool) (open bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) = 0 FROM users) OR (? AND `+signupOpen+`)`, allowed).Scan(&open)
	return open, err
}

// insert prüft die Bedingung cond (fester SQL-Text) im selben Befehl.
func (s *Store) insert(ctx context.Context, name, email, password, cond string, mustChange bool) (User, error) {
	name, email = strings.TrimSpace(name), normalizeEmail(email)
	if err := errors.Join(checkName(name), checkEmail(email)); err != nil {
		return User{}, firstInvalid(err)
	}
	hash, err := s.hashPassword(password)
	if err != nil {
		return User{}, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users(name, email, password_hash, is_admin, must_change_password)
		 SELECT ?, ?, ?, (SELECT COUNT(*) = 0 FROM users), ? WHERE `+cond, name, email, hash, mustChange)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return User{}, err
	} else if n == 0 {
		return User{}, ErrSignupClosed
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	u := User{ID: id, Name: name, Email: email, MustChangePassword: mustChange}
	err = s.db.QueryRowContext(ctx, `SELECT is_admin FROM users WHERE id = ?`, id).Scan(&u.IsAdmin)
	return u, err
}

// firstInvalid holt aus errors.Join den ersten Eingabefehler.
func firstInvalid(err error) error {
	var ve apperr.ValidationError
	if errors.As(err, &ve) {
		return ve
	}
	return err
}

func (s *Store) Authenticate(ctx context.Context, email, password string) (User, error) {
	u, _, err := s.authenticate(ctx, email, password)
	return u, err
}

// authenticate liefert zusätzlich den geprüften Hash (für die Sitzung).
func (s *Store) authenticate(ctx context.Context, email, password string) (User, string, error) {
	var u User
	var hash string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, email, is_admin, must_change_password, password_hash FROM users WHERE email = ?`, normalizeEmail(email)).
		Scan(&u.ID, &u.Name, &u.Email, &u.IsAdmin, &u.MustChangePassword, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		// Gleich lange rechnen wie bei bekannter E-Mail.
		_, _ = bcrypt.GenerateFromPassword([]byte("unbekannt"), s.cost)
		return User{}, "", ErrInvalidCredentials
	}
	if err != nil {
		return User{}, "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, "", ErrInvalidCredentials
	}
	return u, hash, nil
}

// Tokens liegen nur als SHA-256 in der DB; ein DB-Leak öffnet keine Sessions.
func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func (s *Store) CreateSession(ctx context.Context, userID int64) (string, error) {
	var hash string
	if err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&hash); err != nil {
		return "", err
	}
	return s.sessionFor(ctx, userID, hash)
}

// sessionFor legt nur dann eine Sitzung an, wenn das Passwort noch das geprüfte
// ist: sonst entstünde nach einem Zurücksetzen eine Sitzung mit dem alten.
func (s *Store) sessionFor(ctx context.Context, userID int64, passwordHash string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions(token_hash, user_id, expires_at)
		 SELECT ?, id, ? FROM users WHERE id = ? AND password_hash = ?`,
		hashToken(token), s.now().Add(SessionTTL).Unix(), userID, passwordHash)
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return "", errors.Join(ErrInvalidCredentials, err)
	}
	return token, nil
}

func (s *Store) UserBySession(ctx context.Context, token string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.name, u.email, u.is_admin, u.must_change_password FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, hashToken(token), s.now().Unix()).
		Scan(&u.ID, &u.Name, &u.Email, &u.IsAdmin, &u.MustChangePassword)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNoSession
	}
	return u, err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token))
	return err
}

func (s *Store) PruneSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, s.now().Unix())
	return err
}
