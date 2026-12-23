package auth

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// Ein Admin mit vorläufigem Passwort zählt nicht als Ersatz.
func TestKeepsUsableAdmin(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	a, err := s.Register(ctx, "A", "a@example.org", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateUser(ctx, a.ID, "B", "b@example.org", "vorlaeufig")
	if err != nil || !b.MustChangePassword {
		t.Fatal(b, err)
	}
	if err := s.SetAdmin(ctx, a.ID, b.ID, true); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"herabstufen":           s.SetAdmin(ctx, a.ID, a.ID, false),
		"eigenes Konto löschen": s.deleteUser(ctx, a.ID, func(*sql.Tx) error { return nil }),
		"löschen":               s.DeleteByAdmin(ctx, b.ID, a.ID, a.Email),
		"vorläufiges Passwort":  s.SetTempPassword(ctx, b.ID, a.ID, "vorlaeufig2"),
	} {
		if !errors.Is(err, errLastAdmin) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := s.SetAdmin(ctx, a.ID, b.ID, false); err != nil {
		t.Errorf("vorläufigen Admin herabstufen: %v", err)
	}
}

func TestAdminActionsRecheckActor(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	if _, err := s.Register(ctx, "A", "a@example.org", "geheim123"); err != nil {
		t.Fatal(err)
	}
	b, err := s.Register(ctx, "B", "b@example.org", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, b.ID, "C", "c@example.org", "vorlaeufig"); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("anlegen: %v", err)
	}
	if err := s.SetRegistration(ctx, b.ID, false); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("Registrierung: %v", err)
	}
}

func TestResetPassword(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	a, err := s.Register(ctx, "A", "a@example.org", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.CreateSession(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPassword(ctx, " A@example.org ", "neuesgeheim"); err != nil {
		t.Fatal(err)
	}
	if u, err := s.Authenticate(ctx, a.Email, "neuesgeheim"); err != nil || !u.MustChangePassword {
		t.Fatal(u, err)
	}
	if _, err := s.UserBySession(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Errorf("Sitzung lebt noch: %v", err)
	}
	if err := s.ResetPassword(ctx, "x@example.org", "neuesgeheim"); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unbekannt: %v", err)
	}
	if err := s.ResetPassword(ctx, a.Email, "kurz"); err == nil {
		t.Error("zu kurz angenommen")
	}
}
