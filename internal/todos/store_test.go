package todos

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/maint"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

func TestTodos(t *testing.T) {
	db := storagetest.Open(t)
	ctx := context.Background()
	if _, err := db.Exec(`INSERT INTO users(id, name, email, password_hash) VALUES(1, 'a', 'a@x.de', 'h'), (2, 'b', 'b@x.de', 'h')`); err != nil {
		t.Fatal(err)
	}
	carStore := cars.NewStore(db.DB)
	ms := maint.NewStore(db.DB, carStore)
	s := NewStore(db.DB, carStore, ms)
	car, err := carStore.Create(ctx, 1, cars.Input{Manufacturer: "A", Model: "B"})
	if err != nil {
		t.Fatal(err)
	}
	own, err := ms.CreateType(ctx, 1, maint.TypeInput{Label: "Eigene"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := ms.CreateType(ctx, 2, maint.TypeInput{Label: "Fremde"})
	if err != nil {
		t.Fatal(err)
	}
	date := func(s string) *string { return &s }

	for name, in := range map[string]Input{
		"ohne Titel": {Title: " "},
		"Datum":      {Title: "x", Until: date("1.1.2026")},
		"fremde Art": {Title: "x", TypeID: &foreign.ID},
	} {
		if _, err := s.Create(ctx, 1, car.ID, in); !errors.As(err, new(apperr.ValidationError)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := s.Create(ctx, 2, car.ID, Input{Title: "x"}); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("fremdes Fahrzeug: %v", err)
	}

	for _, in := range []Input{
		{Title: "offen"},
		{Title: "spät", Until: date("2027-05-01")},
		{Title: "früh", Until: date("2027-01-01"), TypeID: &own.ID},
	} {
		if _, err := s.Create(ctx, 1, car.ID, in); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.List(ctx, 1, car.ID)
	if err != nil {
		t.Fatal(err)
	}
	titles := []string{}
	for _, x := range list {
		titles = append(titles, x.Title)
	}
	if !slices.Equal(titles, []string{"früh", "spät", "offen"}) || list[0].TypeLabel != "Eigene" {
		t.Fatalf("Liste: %v %q", titles, list[0].TypeLabel)
	}

	id := list[0].ID
	if _, err := s.Update(ctx, 2, id, Input{Title: "y"}); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("fremdes Ändern: %v", err)
	}
	if err := s.Delete(ctx, 2, id); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("fremdes Löschen: %v", err)
	}
	// Eigene Art löschen: die Vormerkung bleibt, nur die Zuordnung entfällt.
	if err := ms.DeleteType(ctx, 1, own.ID); err != nil {
		t.Fatal(err)
	}
	up, err := s.get(ctx, id)
	if err != nil || up.TypeID != nil || up.TypeLabel != "" {
		t.Fatalf("nach Löschen der Art: %+v %v", up, err)
	}

	// Erledigen: fremde oder unbekannte Vormerkung schreibt nichts.
	other, err := carStore.Create(ctx, 1, cars.Input{Manufacturer: "C", Model: "D"})
	if err != nil {
		t.Fatal(err)
	}
	types, err := ms.Types(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	visit := maint.VisitInput{Date: "2026-01-01", Items: []maint.ItemInput{{TypeID: types[0].ID}}, TodoID: &id}
	if _, err := ms.CreateVisit(ctx, 1, other.ID, visit); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("Vormerkung eines anderen Fahrzeugs: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM visits`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("Termine: %d %v", n, err)
	}
	if _, err := ms.CreateVisit(ctx, 1, car.ID, visit); err != nil {
		t.Fatal(err)
	}
	if _, err := s.get(ctx, id); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("Vormerkung noch da: %v", err)
	}

	// Fahrzeug und Benutzer lassen sich mit Vormerkungen löschen.
	if err := carStore.Delete(ctx, 1, car.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, 1, other.ID, Input{Title: "z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM users WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
}
