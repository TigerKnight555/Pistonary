package auth

import (
	"context"
	"testing"
	"time"
)

func TestResetCodes(t *testing.T) {
	var c resetCodes
	now := time.Now()
	code := c.issue(1, "alt", now)
	if len(code) != codeLen || c.issue(1, "alt", now.Add(codePause-1)) != "" {
		t.Fatal("Ausstellen")
	}
	if _, ok := c.redeem(2, code, now); ok {
		t.Fatal("fremdes Konto")
	}
	for range codeTries {
		if _, ok := c.redeem(1, "AAAAAAAA", now); ok {
			t.Fatal("falscher Code")
		}
	}
	if _, ok := c.redeem(1, code, now); ok {
		t.Fatal("zu viele Versuche")
	}
	code = c.issue(1, "alt", now)
	if _, ok := c.redeem(1, code, now.Add(codeTTL)); ok {
		t.Fatal("abgelaufen")
	}
	code = c.issue(1, "alt", now)
	if old, ok := c.redeem(1, code, now.Add(codeTTL-1)); !ok || old != "alt" {
		t.Fatal("gültiger Code abgelehnt")
	}
	if _, ok := c.redeem(1, code, now); ok {
		t.Fatal("zweimal verwendet")
	}
}

// Ein inzwischen geändertes Passwort entwertet den Code.
func TestResetCodeAfterChange(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	u, err := s.Register(ctx, "A", "a@example.org", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{Store: s}
	var code string
	h.CodeSenders = []CodeSender{func(_ context.Context, _ User, issue func() string) (bool, error) {
		code = issue()
		return true, nil
	}}
	if err := h.forgot(ctx, u.Email); err != nil || code == "" {
		t.Fatal(code, err)
	}
	if err := s.ResetPassword(ctx, u.Email, "vorlaeufig"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.reset(ctx, u.Email, code, "neuesgeheim"); err != errBadCode {
		t.Fatal(err)
	}
}
