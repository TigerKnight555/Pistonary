package maint

import (
	"context"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

// Die Kaskade beim Löschen eines Benutzers (Phase 10) darf nicht an verwendeten
// eigenen Wartungsarten scheitern.
func TestDeleteUserCascades(t *testing.T) {
	db := storagetest.Open(t)
	ctx := context.Background()
	if _, err := db.Exec(`INSERT INTO users(id, name, email, password_hash) VALUES(1, 'a', 'a@x.de', 'h')`); err != nil {
		t.Fatal(err)
	}
	carStore := cars.NewStore(db.DB)
	s := NewStore(db.DB, carStore)
	car, err := carStore.Create(ctx, 1, cars.Input{Manufacturer: "A", Model: "B"})
	if err != nil {
		t.Fatal(err)
	}
	typ, err := s.CreateType(ctx, 1, TypeInput{Label: "Eigene"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateVisit(ctx, 1, car.ID, VisitInput{Date: "2026-01-01", Items: []ItemInput{{TypeID: typ.ID}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM users WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
}
