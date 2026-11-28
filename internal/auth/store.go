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
)

type User struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	IsAdmin bool   `json:"isAdmin"`
}

type Store struct {
	db   *sql.DB
	now  func() time.Time
	cost int
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db, now: time.Now, cost: bcrypt.DefaultCost}
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func (s *Store) Register(ctx context.Context, name, email, password string) (User, error) {
	name, email = strings.TrimSpace(name), normalizeEmail(email)
	switch {
	case name == "":
		return User{}, apperr.Invalid("Bitte einen Namen angeben.")
	case !strings.Contains(email, "@"):
		return User{}, apperr.Invalid("Bitte eine gültige E-Mail angeben.")
	case len(password) < MinPasswordLen:
		return User{}, apperr.Invalid(fmt.Sprintf("Das Passwort braucht mindestens %d Zeichen.", MinPasswordLen))
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return User{}, apperr.Invalid("Das Passwort darf höchstens 72 Zeichen haben.")
	}
	if err != nil {
		return User{}, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users(name, email, password_hash, is_admin)
		 VALUES(?, ?, ?, (SELECT COUNT(*) = 0 FROM users))`, name, email, string(hash))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	u := User{ID: id, Name: name, Email: email}
	err = s.db.QueryRowContext(ctx, `SELECT is_admin FROM users WHERE id = ?`, id).Scan(&u.IsAdmin)
	return u, err
}

func (s *Store) Authenticate(ctx context.Context, email, password string) (User, error) {
	var u User
	var hash string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, email, is_admin, password_hash FROM users WHERE email = ?`, normalizeEmail(email)).
		Scan(&u.ID, &u.Name, &u.Email, &u.IsAdmin, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, ErrInvalidCredentials
	}
	return u, nil
}

// Tokens liegen nur als SHA-256 in der DB; ein DB-Leak öffnet keine Sessions.
func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func (s *Store) CreateSession(ctx context.Context, userID int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions(token_hash, user_id, expires_at) VALUES(?, ?, ?)`,
		hashToken(token), userID, s.now().Add(SessionTTL).Unix())
	return token, err
}

func (s *Store) UserBySession(ctx context.Context, token string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.name, u.email, u.is_admin FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, hashToken(token), s.now().Unix()).
		Scan(&u.ID, &u.Name, &u.Email, &u.IsAdmin)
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
