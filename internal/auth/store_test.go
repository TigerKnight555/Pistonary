package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

var ctx = context.Background()

func newStore(t *testing.T) *Store {
	s := NewStore(storagetest.Open(t).DB)
	s.cost = bcrypt.MinCost // schnelle Tests
	return s
}

func TestRegisterAndAuthenticate(t *testing.T) {
	s := newStore(t)
	u, err := s.Register(ctx, " Test ", " Test@Example.org ", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	if u.ID == 0 || u.Name != "Test" || u.Email != "test@example.org" {
		t.Fatalf("unerwarteter Benutzer: %+v", u)
	}
	got, err := s.Authenticate(ctx, "TEST@example.org", "geheim123")
	if err != nil || got.ID != u.ID {
		t.Fatalf("Authenticate: %+v, %v", got, err)
	}
}

func TestRegisterRejectsDuplicateEmail(t *testing.T) {
	s := newStore(t)
	if _, err := s.Register(ctx, "A", "a@example.org", "geheim123"); err != nil {
		t.Fatal(err)
	}
	_, err := s.Register(ctx, "B", "A@example.org", "geheim123")
	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("erwartet ErrEmailTaken, bekommen %v", err)
	}
}

func TestRegisterValidation(t *testing.T) {
	s := newStore(t)
	cases := []struct{ name, email, pw string }{
		{"", "a@example.org", "geheim123"},
		{"A", "keine-mail", "geheim123"},
		{"A", "a@example.org", "kurz"},
	}
	for _, c := range cases {
		_, err := s.Register(ctx, c.name, c.email, c.pw)
		var ve apperr.ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%+v: erwartet ValidationError, bekommen %v", c, err)
		}
	}
}

func TestAuthenticateWrongPassword(t *testing.T) {
	s := newStore(t)
	s.Register(ctx, "A", "a@example.org", "geheim123")
	if _, err := s.Authenticate(ctx, "a@example.org", "falsch123"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("falsches Passwort: %v", err)
	}
	if _, err := s.Authenticate(ctx, "nobody@example.org", "geheim123"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unbekannte E-Mail: %v", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	s := newStore(t)
	u, _ := s.Register(ctx, "A", "a@example.org", "geheim123")
	token, err := s.CreateSession(ctx, u.ID)
	if err != nil || len(token) < 40 {
		t.Fatalf("CreateSession: %q, %v", token, err)
	}
	got, err := s.UserBySession(ctx, token)
	if err != nil || got.ID != u.ID {
		t.Fatalf("UserBySession: %+v, %v", got, err)
	}
	if err := s.DeleteSession(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Fatalf("nach Logout: %v", err)
	}
}

func TestSessionExpires(t *testing.T) {
	s := newStore(t)
	u, _ := s.Register(ctx, "A", "a@example.org", "geheim123")
	token, _ := s.CreateSession(ctx, u.ID)
	s.now = func() time.Time { return time.Now().Add(SessionTTL + time.Hour) }
	if _, err := s.UserBySession(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Fatalf("abgelaufene Session gilt noch: %v", err)
	}
	if err := s.PruneSessions(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestFirstUserIsAdmin(t *testing.T) {
	s := newStore(t)
	a, err := s.Register(ctx, "A", "a@example.org", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Register(ctx, "B", "b@example.org", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	if !a.IsAdmin || b.IsAdmin {
		t.Fatalf("Register: a=%v b=%v", a.IsAdmin, b.IsAdmin)
	}
	if u, _ := s.Authenticate(ctx, "a@example.org", "geheim123"); !u.IsAdmin {
		t.Fatal("Authenticate verliert IsAdmin")
	}
	token, _ := s.CreateSession(ctx, b.ID)
	if u, _ := s.UserBySession(ctx, token); u.IsAdmin || u.ID != b.ID {
		t.Fatalf("UserBySession: %+v", u)
	}
}
