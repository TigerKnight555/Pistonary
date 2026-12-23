package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/backup"
	"github.com/TigerKnight555/Pistonary/internal/storage"
)

// Der Server (hier: offene Datenbank samt geteilter Sperre) darf dabei laufen.
func TestResetPasswordCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PISTONARY_DATA_DIR", dir)
	if err := runResetPassword([]string{"a@example.org"}, strings.NewReader("neuesgeheim\n"), io.Discard); err == nil {
		t.Fatal("ohne Datenbank angenommen")
	}
	db, err := storage.Open(filepath.Join(dir, "pistonary.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	release, err := backup.Share(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	s := auth.NewStore(db.DB)
	if _, err := s.Register(t.Context(), "A", "a@example.org", "geheim123"); err != nil {
		t.Fatal(err)
	}
	if err := runResetPassword([]string{"a@example.org", "neuesgeheim"}, strings.NewReader(""), io.Discard); err == nil {
		t.Fatal("Passwort als Argument angenommen")
	}
	if err := runResetPassword([]string{"a@example.org"}, strings.NewReader("\ufeffneues geheim \r\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if u, err := s.Authenticate(t.Context(), "a@example.org", "neues geheim "); err != nil || !u.MustChangePassword {
		t.Fatal(u, err)
	}
}
