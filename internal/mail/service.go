package mail

import (
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

const (
	key      = "mail" // in app_settings, als JSON
	maxTests = 5      // Testmails je Admin in 15 Minuten
	maxCodes = 30     // Codes insgesamt in 15 Minuten, damit niemand das Postfach zum Fluten benutzt
)

type Service struct {
	db    *sql.DB
	roots *x509.CertPool // nil = die des Systems; nur Tests setzen eigene
	limit auth.Limiter

	// Confirm prüft das Passwort des Admins; bei false ist die Antwort geschrieben.
	Confirm func(w http.ResponseWriter, r *http.Request, userID int64, password string) bool

	mu      sync.Mutex
	lastErr string // Ergebnis des letzten Versands, bis zum Neustart
}

// New: roots ist nur für Tests gedacht (nil im Betrieb).
func New(db *sql.DB, roots *x509.CertPool) *Service { return &Service{db: db, roots: roots} }

func (s *Service) load(ctx context.Context) (c config, found bool, err error) {
	var raw string
	err = s.db.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return config{Port: 587}, false, nil
	}
	if err != nil {
		return config{}, false, err
	}
	if json.Unmarshal([]byte(raw), &c) != nil {
		return config{Port: 587}, false, nil // unlesbar: neu einrichten
	}
	return c, true, nil
}

// Ready: Es ist ein Postfach eingetragen.
func (s *Service) Ready(ctx context.Context) bool {
	_, found, err := s.load(ctx)
	return err == nil && found
}

func (s *Service) send(ctx context.Context, c config, to, subject, body string) error {
	err := send(ctx, c, s.roots, to, subject, body, time.Now())
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastErr = ""
	if err != nil {
		s.lastErr = err.Error()
	}
	return err
}

// SendTo schickt eine Nachricht an die Adresse des Kontos (remind.Mailer).
func (s *Service) SendTo(ctx context.Context, userID int64, subject, text string) error {
	c, found, err := s.load(ctx)
	if err != nil {
		return err
	}
	if !found {
		return sendError{"Der E-Mail-Versand ist nicht eingerichtet."}
	}
	var to string
	if err := s.db.QueryRowContext(ctx, `SELECT email FROM users WHERE id = ?`, userID).Scan(&to); err != nil {
		return err
	}
	return s.send(ctx, c, to, subject, text)
}

// SendCode schickt den Einmal-Code an die Adresse des Kontos (auth.CodeSender).
func (s *Service) SendCode(ctx context.Context, u auth.User, issue func() string) (sent bool, err error) {
	c, found, err := s.load(ctx)
	if err != nil || !found {
		return false, err
	}
	code := issue()
	if code == "" {
		return true, nil
	}
	if !s.limit.Take("codes", maxCodes, time.Now()) {
		return false, errors.New("zu viele Codes per E-Mail in kurzer Zeit")
	}
	err = s.send(ctx, c, u.Email, "Pistonary: Passwort vergessen",
		"Hallo,\n\ndein Code zum Zurücksetzen des Passworts:\n\n"+code+
			"\n\nGib ihn auf der Seite ein, auf der du ihn angefordert hast. Er gilt 15 Minuten.\n\n"+
			"Warst du das nicht, ignoriere diese E-Mail. Dein Passwort bleibt unverändert.\n")
	return err == nil, err
}

// view zeigt nie das Passwort.
type view struct {
	Configured  bool   `json:"configured"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	TLS         bool   `json:"tls"`
	Username    string `json:"username"`
	HasPassword bool   `json:"hasPassword"`
	From        string `json:"from"`
	LastError   string `json:"lastError"`
}

func (s *Service) Routes(mux httpx.Router, admin func(http.Handler) http.Handler) {
	handle := func(pattern string, f func(http.ResponseWriter, *http.Request, auth.User) error) {
		mux.Handle(pattern, admin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, _ := auth.UserFrom(r.Context())
			w.Header().Set("Cache-Control", "no-store")
			if err := f(w, r, u); err != nil {
				httpx.WriteAppError(w, err)
			}
		})))
	}
	handle("GET /api/system/mail", s.get)
	handle("PUT /api/system/mail", s.put)
	handle("DELETE /api/system/mail", s.remove)
	handle("POST /api/system/mail/test", s.test)
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	c, found, err := s.load(r.Context())
	if err != nil {
		return err
	}
	s.mu.Lock()
	last := s.lastErr
	s.mu.Unlock()
	httpx.WriteJSON(w, http.StatusOK, view{found, c.Host, c.Port, c.TLS, c.Username, c.Password != "", c.From, last})
	return nil
}

var hostname = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

func (c *config) check() error {
	c.Host, c.Username, c.From = strings.TrimSpace(c.Host), strings.TrimSpace(c.Username), strings.TrimSpace(c.From)
	switch {
	case !hostname.MatchString(c.Host):
		return apperr.Invalid("Bitte den Namen des Mailservers angeben, z. B. smtp.example.org.")
	case c.Port < 1 || c.Port > 65535:
		return apperr.Invalid("Bitte einen Port von 1 bis 65535 angeben.")
	case len(c.Username) > 254 || len(c.Password) > 500 || strings.ContainsAny(c.Username+c.Password, "\r\n\x00"):
		return apperr.Invalid("Benutzername oder Passwort sind ungültig.")
	case c.Username != "" && c.Password == "":
		return apperr.Invalid("Bitte das Passwort des Postfachs angeben.")
	}
	if _, ok := plainAddress(c.From); !ok {
		return apperr.Invalid("Bitte eine gültige Absender-Adresse angeben.")
	}
	return nil
}

func (s *Service) put(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var in struct {
		config
		Confirm string `json:"confirm"` // Pistonary-Passwort des Admins
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return apperr.Invalid("Ungültige Anfrage.") // die Meldung des Dekoders könnte Eingaben wiederholen
	}
	old, _, err := s.load(r.Context())
	if err != nil {
		return err
	}
	c := in.config
	c.Host, c.Username = strings.TrimSpace(c.Host), strings.TrimSpace(c.Username)
	if c.Username == "" {
		c.Password = ""
	} else if c.Password == "" && c.Host == old.Host && c.Port == old.Port && c.Username == old.Username {
		// Nur für denselben Server behalten: sonst ginge das Passwort an einen fremden.
		c.Password = old.Password
	}
	if err := c.check(); err != nil {
		return err
	}
	// Über das Postfach laufen Codes für alle Konten: deshalb nicht ohne Passwort.
	if in.Confirm == "" {
		return apperr.Invalid("Bitte zur Bestätigung dein Pistonary-Passwort eingeben.")
	}
	if s.Confirm == nil {
		return apperr.ErrForbidden
	}
	if !s.Confirm(w, r, u.ID, in.Confirm) {
		return nil
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(r.Context(), `INSERT INTO app_settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, string(raw)); err != nil {
		return err
	}
	s.mu.Lock()
	s.lastErr = ""
	s.mu.Unlock()
	return s.get(w, r, u)
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	if _, err := s.db.ExecContext(r.Context(), `DELETE FROM app_settings WHERE key = ?`, key); err != nil {
		return err
	}
	s.mu.Lock()
	s.lastErr = ""
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// test schickt eine Nachricht an die eigene Adresse.
func (s *Service) test(w http.ResponseWriter, r *http.Request, u auth.User) error {
	c, found, err := s.load(r.Context())
	if err != nil {
		return err
	}
	if !found {
		return apperr.Invalid("Bitte zuerst das Postfach speichern.")
	}
	if !s.limit.Take("test|"+u.Email, maxTests, time.Now()) {
		httpx.WriteError(w, http.StatusTooManyRequests, "Zu viele Testmails. Bitte in 15 Minuten erneut versuchen.")
		return nil
	}
	if err := s.send(r.Context(), c, u.Email, "Pistonary: Testmail",
		"Hallo,\n\nder E-Mail-Versand von Pistonary funktioniert. Codes für vergessene Passwörter kommen auf diesem Weg.\n"); err != nil {
		httpx.WriteError(w, http.StatusBadGateway, err.Error())
		return nil
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"to": u.Email})
	return nil
}
