package storage

import (
	"path/filepath"
	"testing"
)

func TestOpenAppliesMigrations(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='users'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("Tabelle users fehlt")
	}
	var fk int
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Fatal("foreign_keys ist nicht aktiv")
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var first int
	db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&first)
	db.Close()

	db, err = Open(path)
	if err != nil {
		t.Fatalf("zweites Öffnen: %v", err)
	}
	defer db.Close()
	var second int
	db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&second)
	if first == 0 || first != second {
		t.Fatalf("Migrationen: erst %d, dann %d", first, second)
	}
}
