package auth

import (
	"context"
	"errors"
	"net/http"

	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

const CookieName = "pistonary_session"

type ctxKey struct{}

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
	AllowSignup   bool
	SecureCookies bool
}

func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/config", h.handleConfig)
	mux.HandleFunc("POST /api/auth/register", h.handleRegister)
	mux.HandleFunc("POST /api/auth/login", h.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", h.handleLogout)
	mux.Handle("GET /api/auth/me", h.Require(http.HandlerFunc(h.handleMe)))
}

// Require lässt nur Anfragen mit gültiger Session durch und legt den
// Benutzer in den Context.
func (h *Handler) Require(next http.Handler) http.Handler {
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
		next.ServeHTTP(w, r.WithContext(withUser(r.Context(), u)))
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
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"allowSignup": h.AllowSignup})
}

func (h *Handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !h.AllowSignup {
		httpx.WriteError(w, http.StatusForbidden, "Die Registrierung ist deaktiviert.")
		return
	}
	var c credentials
	if err := httpx.DecodeJSON(w, r, &c); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	u, err := h.Store.Register(r.Context(), c.Name, c.Email, c.Password)
	if errors.Is(err, ErrEmailTaken) {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	h.startSession(w, r, u, http.StatusCreated)
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := httpx.DecodeJSON(w, r, &c); err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	u, err := h.Store.Authenticate(r.Context(), c.Email, c.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		httpx.WriteError(w, http.StatusUnauthorized, err.Error())
		return
	}
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	h.startSession(w, r, u, http.StatusOK)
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

func (h *Handler) handleMe(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	httpx.WriteJSON(w, http.StatusOK, u)
}

func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, u User, status int) {
	token, err := h.Store.CreateSession(r.Context(), u.ID)
	if err != nil {
		httpx.WriteAppError(w, err)
		return
	}
	http.SetCookie(w, h.cookie(token, int(SessionTTL.Seconds())))
	httpx.WriteJSON(w, status, u)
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
