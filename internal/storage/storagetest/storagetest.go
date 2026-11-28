// Package storagetest stellt eine frische Test-Datenbank bereit.
package storagetest

import (
	"path/filepath"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/storage"
)

func Open(t testing.TB) *storage.DB {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
