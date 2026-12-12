package fuel

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

var ctx = context.Background()

func insertUser(t *testing.T, db *sql.DB, email string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO users(name, email, password_hash) VALUES('Test', ?, 'x')`, email)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

// setup liefert Store, Benutzer a und b sowie ein Fahrzeug von a.
func setup(t *testing.T) (s *Store, a, b, carID int64) {
	db := storagetest.Open(t)
	cs := cars.NewStore(db.DB)
	a, b = insertUser(t, db.DB, "a@example.org"), insertUser(t, db.DB, "b@example.org")
	c, err := cs.Create(ctx, a, cars.Input{Manufacturer: "Toyota", Model: "Celica"})
	if err != nil {
		t.Fatal(err)
	}
	return NewStore(db.DB, cs), a, b, c.ID
}

func in(date string, km float64) Input {
	return Input{Date: date, Liters: 40, PriceCents: 6000, MileageKm: km}
}

func TestCRUD(t *testing.T) {
	s, a, _, car := setup(t)
	r, err := s.Create(ctx, a, car, Input{Date: "2026-01-02", Liters: 41.5, PriceCents: 7012, MileageKm: 1000.5, Partial: true, Station: " Aral "})
	if err != nil {
		t.Fatal(err)
	}
	if r.ID == 0 || r.CarID != car || !r.Partial || r.Missed || r.Station != "Aral" || r.Liters != 41.5 || r.MileageKm != 1000.5 {
		t.Fatalf("Tankung: %+v", r)
	}
	if _, err := s.Create(ctx, a, car, in("2026-01-01", 900)); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx, a, car)
	if err != nil || len(list) != 2 || list[0].Date != "2026-01-01" {
		t.Fatalf("Liste: %+v %v", list, err)
	}
	upd := in("2026-01-03", 1100)
	upd.Missed = true
	u, err := s.Update(ctx, a, r.ID, upd)
	if err != nil || u.Date != "2026-01-03" || u.Partial || !u.Missed {
		t.Fatalf("Update: %+v %v", u, err)
	}
	if err := s.Delete(ctx, a, r.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, a, r.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("zweites Löschen: %v", err)
	}
}

func TestInvalidInput(t *testing.T) {
	s, a, _, car := setup(t)
	if _, err := s.Create(ctx, a, car, Input{Date: "x", Liters: 1}); err == nil {
		t.Fatal("ungültiges Datum")
	}
	r, _ := s.Create(ctx, a, car, in("2026-01-01", 1))
	if _, err := s.Update(ctx, a, r.ID, Input{Date: "2026-01-01"}); err == nil {
		t.Fatal("Liter 0 beim Update")
	}
}

func TestForeignCarIsNotFound(t *testing.T) {
	s, a, b, car := setup(t)
	r, _ := s.Create(ctx, a, car, in("2026-01-01", 1000))
	checks := map[string]error{}
	_, checks["list"] = s.List(ctx, b, car)
	_, checks["create"] = s.Create(ctx, b, car, in("2026-01-01", 1))
	_, checks["update"] = s.Update(ctx, b, r.ID, in("2026-01-01", 1))
	checks["delete"] = s.Delete(ctx, b, r.ID)
	_, checks["batch"] = s.Batch(ctx, b, car, []Input{in("2026-01-01", 1)})
	_, checks["stats"] = s.Stats(ctx, b, car, "cons", "all", "2026-02-01")
	_, checks["unknown car"] = s.List(ctx, a, car+99)
	for name, err := range checks {
		if !errors.Is(err, apperr.ErrNotFound) {
			t.Errorf("%s: %v, erwartet ErrNotFound", name, err)
		}
	}
	if list, _ := s.List(ctx, a, car); len(list) != 1 {
		t.Fatalf("fremder Zugriff hat Daten verändert: %+v", list)
	}
}

func TestBatch(t *testing.T) {
	s, a, _, car := setup(t)
	n, err := s.Batch(ctx, a, car, []Input{in("2026-01-01", 1000), in("2026-01-10", 1500)})
	if err != nil || n != 2 {
		t.Fatalf("Batch: %d %v", n, err)
	}
	_, err = s.Batch(ctx, a, car, []Input{in("2026-02-01", 2000), in("kaputt", 2500)})
	var ve apperr.ValidationError
	if !errors.As(err, &ve) || !strings.Contains(ve.Msg, "Zeile 2") {
		t.Fatalf("Fehler: %v", err)
	}
	if list, _ := s.List(ctx, a, car); len(list) != 2 {
		t.Fatalf("ungültiger Batch darf nichts speichern: %+v", list)
	}
	if _, err := s.Batch(ctx, a, car, nil); err == nil {
		t.Fatal("leerer Batch")
	}
	if _, err := s.Batch(ctx, a, car, make([]Input, MaxBatch+1)); err == nil || !strings.Contains(err.Error(), "Zu viele") {
		t.Fatalf("zu großer Batch: %v", err)
	}
}

func TestCascadeOnCarDelete(t *testing.T) {
	db := storagetest.Open(t)
	cs := cars.NewStore(db.DB)
	a := insertUser(t, db.DB, "a@example.org")
	c, _ := cs.Create(ctx, a, cars.Input{Manufacturer: "VW", Model: "Golf"})
	s := NewStore(db.DB, cs)
	s.Create(ctx, a, c.ID, in("2026-01-01", 1))
	if err := cs.Delete(ctx, a, c.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM refuelings`).Scan(&n)
	if n != 0 {
		t.Fatalf("Tankungen übrig: %d", n)
	}
}
