package auth

// Passwort vergessen: ein Einmal-Code über alle eingerichteten Wege (CodeSenders:
// E-Mail, eigener Discord-Kanal), sonst eine Anfrage an die Admins. Die Antwort verrät nie, ob es das Konto gibt.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

const (
	codeTTL      = 15 * time.Minute
	codeLen      = 8
	codeTries    = 5                                  // Fehlversuche je Code
	codePause    = time.Minute                        // frühestens dann ein neuer Code
	maxForgot    = 5                                  // Anfragen je Konto und Absender
	requestAgain = 24 * time.Hour                     // so lange gilt eine Anfrage als schon gemeldet
	codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // 32 Zeichen, ohne 0/O und 1/I
)

var errBadCode = apperr.Invalid("Der Code ist falsch oder abgelaufen. Bitte einen neuen anfordern.")

// CodeSender schickt dem Benutzer den Code, den issue liefert ("" = eben erst
// verschickt). sent = false ohne Fehler: Der Weg ist nicht eingerichtet.
type CodeSender func(ctx context.Context, u User, issue func() string) (sent bool, err error)

// resetCode liegt nur im Speicher; ein Neustart macht alle Codes ungültig.
type resetCode struct {
	hash     [sha256.Size]byte
	password string // Hash beim Ausstellen: ein inzwischen geändertes Passwort entwertet den Code
	issued   time.Time
	tries    int
}

type resetCodes struct {
	mu sync.Mutex
	m  map[int64]*resetCode
}

func codeHash(userID int64, code string) [sha256.Size]byte {
	return sha256.Sum256(fmt.Appendf(nil, "%d|%s", userID, code))
}

// issue liefert einen neuen Code oder "", wenn gerade erst einer entstand.
func (c *resetCodes) issue(userID int64, password string, now time.Time) string {
	b := make([]byte, codeLen)
	rand.Read(b)
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old := c.m[userID]; old != nil && now.Sub(old.issued) < codePause {
		return ""
	}
	if c.m == nil {
		c.m = map[int64]*resetCode{}
	}
	c.m[userID] = &resetCode{hash: codeHash(userID, string(b)), password: password, issued: now}
	return string(b)
}

// redeem verbraucht den Code und liefert den Passwort-Hash beim Ausstellen.
func (c *resetCodes) redeem(userID int64, code string, now time.Time) (password string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.m[userID]
	if e == nil {
		return "", false
	}
	if now.Sub(e.issued) >= codeTTL || e.tries >= codeTries {
		delete(c.m, userID)
		return "", false
	}
	e.tries++
	h := codeHash(userID, code)
	if subtle.ConstantTimeCompare(h[:], e.hash[:]) != 1 {
		return "", false
	}
	delete(c.m, userID)
	return e.password, true
}

func (c *resetCodes) drop(userID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, userID)
}

// normalizeCode nimmt auch Kleinbuchstaben, Leerzeichen und Bindestriche an.
func normalizeCode(s string) string {
	return strings.ToUpper(strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '-' }), ""))
}

// requestReset vermerkt die Anfrage; fresh: es stand noch keine aktuelle da.
func (s *Store) requestReset(ctx context.Context, userID int64) (fresh bool, err error) {
	now := s.now().UTC()
	res, err := s.db.ExecContext(ctx, `UPDATE users SET reset_requested_at = ?
		WHERE id = ? AND (reset_requested_at IS NULL OR reset_requested_at < ?)`,
		now.Format(time.DateTime), userID, now.Add(-requestAgain).Format(time.DateTime))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// clearRequest: wer sich anmelden kann, braucht keine Hilfe mehr.
func (s *Store) clearRequest(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET reset_requested_at = NULL
		WHERE id = ? AND reset_requested_at IS NOT NULL`, userID)
	return err
}

func (h *Handler) handleForgot(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	email := normalizeEmail(in.Email)
	if err := checkEmail(email); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	if !h.allowSender(w, r) || !h.allow(w, &h.limit, h.limitKey(r, "forgot", email), maxForgot) {
		return
	}
	// Im Hintergrund: Weder Antwort noch Dauer verraten, ob es das Konto gibt.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := h.forgot(ctx, email); err != nil {
			log.Printf("Passwort vergessen: %v", err)
		}
	}()
	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) forgot(ctx context.Context, email string) error {
	var u User
	var hash string
	err := h.Store.db.QueryRowContext(ctx, `SELECT id, name, email, password_hash FROM users WHERE email = ?`, email).
		Scan(&u.ID, &u.Name, &u.Email, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// Alle Wege bekommen denselben Code: Eine veraltete E-Mail-Adresse fällt beim
	// Versand nicht auf.
	issue := sync.OnceValue(func() string { return h.codes.issue(u.ID, hash, h.Store.now()) })
	delivered, failed := false, false
	for _, send := range h.CodeSenders {
		sent, err := send(ctx, u, issue)
		delivered = delivered || sent
		if err != nil {
			failed = true
			log.Printf("Code für Benutzer %d nicht gesendet: %v", u.ID, err)
		}
	}
	if delivered {
		return nil
	}
	if failed {
		h.codes.drop(u.ID) // nicht angekommen: gleich noch einmal möglich
	}
	fresh, err := h.Store.requestReset(ctx, u.ID)
	if err != nil || !fresh || h.TellAdmins == nil {
		return err
	}
	return h.TellAdmins(ctx, u)
}

// handleReset setzt mit dem Code ein neues Passwort und meldet gleich an.
func (h *Handler) handleReset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	email := normalizeEmail(in.Email)
	if err := checkEmail(email); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	// Vor dem Code, damit ein zu kurzes Passwort ihn nicht verbraucht.
	if err := checkPasswordLen(in.Password); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	key := h.limitKey(r, "reset", email)
	if !h.allowSender(w, r) || !h.allow(w, &h.limit, key, maxAttempts) {
		return
	}
	u, token, err := h.reset(r.Context(), email, normalizeCode(in.Code), in.Password)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	h.limit.reset(key)
	h.limit.reset(h.limitKey(r, "login", email))
	h.startSession(w, r, u, token, http.StatusOK)
}

func (h *Handler) reset(ctx context.Context, email, code, password string) (User, string, error) {
	var u User
	err := h.Store.db.QueryRowContext(ctx, `SELECT id, name, email, is_admin FROM users WHERE email = ?`, email).
		Scan(&u.ID, &u.Name, &u.Email, &u.IsAdmin)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, "", errBadCode
	}
	if err != nil {
		return User{}, "", err
	}
	old, ok := h.codes.redeem(u.ID, code, h.Store.now())
	if !ok {
		return User{}, "", errBadCode
	}
	hash, err := h.Store.hashPassword(ctx, password)
	if err != nil {
		return User{}, "", err
	}
	if err := h.Store.replacePassword(ctx, u.ID, old, hash, ""); err != nil {
		if errors.Is(err, errWrongPassword) { // Passwort inzwischen geändert
			err = errBadCode
		}
		return User{}, "", err
	}
	token, err := h.Store.sessionFor(ctx, u.ID, hash)
	return u, token, err
}

// Confirm prüft für andere Pakete das Passwort des angemeldeten Benutzers; bei
// false ist die Antwort schon geschrieben.
func (h *Handler) Confirm(w http.ResponseWriter, r *http.Request, userID int64, password string) bool {
	_, key, ok := h.checkPassword(w, r, userID, password)
	if ok {
		h.limit.reset(key)
	}
	return ok
}
