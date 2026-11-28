package auth

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/httpx/httpxtest"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

func newHandler(t *testing.T, allowSignup bool) http.Handler {
	s := NewStore(storagetest.Open(t).DB)
	s.cost = bcrypt.MinCost
	mux := http.NewServeMux()
	(&Handler{Store: s, AllowSignup: allowSignup}).Routes(mux)
	return httpx.JSONOnly(mux)
}

var creds = map[string]string{"name": "Test", "email": "test@example.org", "password": "geheim123"}

func TestAuthFlow(t *testing.T) {
	h := newHandler(t, true)
	reg := httpxtest.Call(t, h, "POST", "/api/auth/register", creds, nil)
	if reg.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", reg.Code, reg.Body)
	}
	cookies := reg.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != CookieName || !cookies[0].HttpOnly {
		t.Fatalf("Session-Cookie fehlt oder ist nicht HttpOnly: %+v", cookies)
	}

	me := httpxtest.Call(t, h, "GET", "/api/auth/me", nil, cookies)
	var u User
	json.Unmarshal(me.Body.Bytes(), &u)
	if me.Code != 200 || u.Email != "test@example.org" {
		t.Fatalf("me: %d %s", me.Code, me.Body)
	}

	if out := httpxtest.Call(t, h, "POST", "/api/auth/logout", nil, cookies); out.Code != http.StatusNoContent {
		t.Fatalf("logout: %d", out.Code)
	}
	if again := httpxtest.Call(t, h, "GET", "/api/auth/me", nil, cookies); again.Code != http.StatusUnauthorized {
		t.Fatalf("me nach logout: %d", again.Code)
	}

	login := httpxtest.Call(t, h, "POST", "/api/auth/login",
		map[string]string{"email": "TEST@example.org", "password": "geheim123"}, nil)
	if login.Code != 200 || len(login.Result().Cookies()) != 1 {
		t.Fatalf("login: %d %s", login.Code, login.Body)
	}
}

func TestRegisterDuplicate(t *testing.T) {
	h := newHandler(t, true)
	httpxtest.Call(t, h, "POST", "/api/auth/register", creds, nil)
	if rec := httpxtest.Call(t, h, "POST", "/api/auth/register", creds, nil); rec.Code != http.StatusConflict {
		t.Fatalf("doppelte E-Mail: %d", rec.Code)
	}
}

func TestRegisterDisabled(t *testing.T) {
	h := newHandler(t, false)
	if rec := httpxtest.Call(t, h, "POST", "/api/auth/register", creds, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("register trotz Sperre: %d", rec.Code)
	}
	cfg := httpxtest.Call(t, h, "GET", "/api/auth/config", nil, nil)
	if !strings.Contains(cfg.Body.String(), `"allowSignup":false`) {
		t.Fatalf("config: %s", cfg.Body)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	h := newHandler(t, true)
	httpxtest.Call(t, h, "POST", "/api/auth/register", creds, nil)
	rec := httpxtest.Call(t, h, "POST", "/api/auth/login",
		map[string]string{"email": "test@example.org", "password": "falsch123"}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("falsches Passwort: %d", rec.Code)
	}
}

func TestMeWithoutCookie(t *testing.T) {
	h := newHandler(t, true)
	if rec := httpxtest.Call(t, h, "GET", "/api/auth/me", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("ohne Cookie: %d", rec.Code)
	}
}
