package auth

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/netip"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/prefs"
)

const CookieName = "pistonary_session"

type ctxKey struct{}
type tokenKey struct{}

func withUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// UserFrom liefert den angemeldeten Benutzer (nur hinter Require gesetzt).
func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

type Handler struct {
	Store         *Store
	AllowSignup   bool // false: per Konfiguration geschlossen, der Schalter ändert daran nichts
	SecureCookies bool
	// CarAccess prüft, ob der Benutzer das Fahrzeug sehen darf (gewähltes Fahrzeug).
	CarAccess func(ctx context.Context, userID, carID int64) error
	// TrustedProxies: nur von ihnen gilt X-Forwarded-For (siehe sender).
	TrustedProxies []netip.Prefix

	// SendCode schickt über den freigegebenen Kanal des Benutzers einen Code, den
	// issue erzeugt; sent = false: es gibt keinen solchen Kanal. TellAdmins meldet
	// eine Anfrage. Beide dürfen fehlen.
	SendCode   func(ctx context.Context, userID int64, issue func() string) (sent bool, err error)
	TellAdmins func(ctx context.Context, u User) error

	codes   resetCodes
	limit   limiter // je Konto und Absender
	senders limiter // je Absender, über alle Konten
}

func (h *Handler) allowSender(w http.ResponseWriter, r *http.Request) bool {
	return h.allow(w, &h.senders, h.sender(r), maxPerSender)
}

func (h *Handler) Routes(mux httpx.Router) {
	mux.HandleFunc("GET /api/auth/config", h.handleConfig)
	mux.HandleFunc("POST /api/auth/register", h.handleRegister)
	mux.HandleFunc("POST /api/auth/login", h.handleLogin)
	mux.HandleFunc("POST /api/auth/forgot", h.handleForgot)
	mux.HandleFunc("POST /api/auth/reset", h.handleReset)
	mux.HandleFunc("POST /api/auth/logout", h.handleLogout)
	mux.Handle("GET /api/auth/me", h.session(http.HandlerFunc(h.handleMe)))
	h.accountRoutes(mux)
	h.adminRoutes(mux)
}

// Require lässt nur Anfragen mit gültiger Session durch und legt den
// Benutzer in den Context. Wer sein vorläufiges Passwort noch ändern muss,
// bleibt draußen.
func (h *Handler) Require(next http.Handler) http.Handler {
	return h.session(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := UserFrom(r.Context()); u.MustChangePassword {
			httpx.WriteJSON(w, http.StatusForbidden, map[string]any{
				"error": "Bitte zuerst das Passwort ändern.", "mustChangePassword": true})
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// session prüft nur die Anmeldung. Ohne Passwortsperre nutzen sie allein
// /api/auth/me und die Passwortänderung.
func (h *Handler) session(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(CookieName)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "Bitte anmelden.")
			return
		}
		u, err := h.Store.UserBySession(r.Context(), c.Value)
		if errors.Is(err, ErrNoSession) {
			httpx.WriteError(w, http.StatusUnauthorized, "Bitte anmelden.")
			return
		}
		if err != nil {
			httpx.WriteAppError(w, err)
			return
		}
		ctx := context.WithValue(withUser(r.Context(), u), tokenKey{}, c.Value)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireAdmin lässt nur angemeldete Admins durch.
func (h *Handler) RequireAdmin(next http.Handler) http.Handler {
	return h.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := UserFrom(r.Context()); !u.IsAdmin {
			httpx.WriteError(w, http.StatusForbidden, "Nur für Administratoren.")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

type credentials struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) handleConfig(w http.ResponseWriter, r *http.Request) {
	open, err := h.Store.SignupOpen(r.Context(), h.AllowSignup)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"allowSignup": open})
}

func (h *Handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := httpx.DecodeJSON(w, r, &c); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	if !h.allowSender(w, r) {
		return
	}
	u, err := h.Store.SignUp(r.Context(), c.Name, c.Email, c.Password, h.AllowSignup)
	switch {
	case errors.Is(err, ErrSignupClosed):
		httpx.WriteError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrEmailTaken):
		httpx.WriteError(w, http.StatusConflict, err.Error())
	case err != nil:
		httpx.WriteAppError(w, err)
	default:
		token, err := h.Store.CreateSession(r.Context(), u.ID)
		if err != nil {
			httpx.WriteAppError(w, err)
			return
		}
		h.startSession(w, r, u, token, http.StatusCreated)
	}
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := httpx.DecodeJSON(w, r, &c); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	email := normalizeEmail(c.Email)
	if len(email) > maxEmailLen {
		httpx.WriteError(w, http.StatusUnauthorized, ErrInvalidCredentials.Error())
		return
	}
	key := h.limitKey(r, "login", email)
	if !h.allowSender(w, r) || !h.allow(w, &h.limit, key, maxAttempts) {
		return
	}
	u, hash, err := h.Store.authenticate(r.Context(), c.Email, c.Password)
	var token string
	if err == nil {
		token, err = h.Store.sessionFor(r.Context(), u.ID, hash)
	}
	if errors.Is(err, ErrInvalidCredentials) {
		httpx.WriteError(w, http.StatusUnauthorized, ErrInvalidCredentials.Error())
		return
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	h.limit.reset(key)
	if err := h.Store.clearRequest(r.Context(), u.ID); err != nil {
		log.Printf("Anfrage zum Passwort nicht entfernt: %v", err)
	}
	h.startSession(w, r, u, token, http.StatusOK)
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		if err := h.Store.DeleteSession(r.Context(), c.Value); err != nil {
			httpx.WriteAppError(w, err)
			return
		}
	}
	http.SetCookie(w, h.cookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

// Me ist der angemeldete Benutzer samt Einstellungen.
type Me struct {
	User
	Settings prefs.Settings `json:"settings"`
}

// me lädt die Einstellungen; ein gewähltes, aber nicht (mehr) sichtbares
// Fahrzeug fällt weg.
func (h *Handler) me(ctx context.Context, u User) (Me, error) {
	set, err := prefs.Load(ctx, h.Store.db, u.ID)
	if err != nil {
		return Me{}, err
	}
	if id := set.SelectedCarID; id != nil && h.CarAccess != nil {
		err := h.CarAccess(ctx, u.ID, *id)
		if errors.Is(err, apperr.ErrNotFound) || errors.Is(err, apperr.ErrForbidden) {
			set.SelectedCarID = nil
		} else if err != nil {
			return Me{}, err
		}
	}
	return Me{User: u, Settings: set}, nil
}

func (h *Handler) writeMe(w http.ResponseWriter, r *http.Request, u User, status int) {
	me, err := h.me(r.Context(), u)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, status, me)
}

func (h *Handler) handleMe(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	h.writeMe(w, r, u, http.StatusOK)
}

func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, u User, token string, status int) {
	http.SetCookie(w, h.cookie(token, int(SessionTTL.Seconds())))
	h.writeMe(w, r, u, status)
}

func (h *Handler) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	}
}
