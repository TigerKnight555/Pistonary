package undo

import (
	"context"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

// Bricht der Browser die Anfrage ab, wird trotzdem fertig zurückgeholt.
func TestRestoreIgnoresCancel(t *testing.T) {
	db := storagetest.Open(t)
	for _, q := range []string{
		`INSERT INTO users(id, name, email, password_hash) VALUES(1, 'a', 'a@example.org', 'x')`,
		`INSERT INTO cars(id, owner_id, manufacturer, model) VALUES(1, 1, 'T', 'C')`,
		`INSERT INTO todos(id, car_id, title) VALUES(1, 1, 'Rost')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s := NewStore(db.DB, uploads.In(t.TempDir()))
	snap, err := s.capture(t.Context(), "/api/todos/1")
	if err != nil || snap == nil {
		t.Fatal(snap, err)
	}
	if _, err := db.Exec(`DELETE FROM todos`); err != nil {
		t.Fatal(err)
	}
	token := s.register(1, snap)
	defer s.Flush()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.Restore(ctx, 1, token); err != nil {
		t.Fatal(err)
	}
}
