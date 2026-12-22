package cars

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

var ctx = context.Background()

func ptr[T any](v T) *T { return &v }

func insertUser(t *testing.T, db *sql.DB, email string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO users(name, email, password_hash) VALUES('Test', ?, 'x')`, email)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

// setup liefert Store und zwei Benutzer a und b.
func setup(t *testing.T) (*Store, int64, int64) {
	db := storagetest.Open(t)
	return NewStore(db.DB), insertUser(t, db.DB, "a@example.org"), insertUser(t, db.DB, "b@example.org")
}

func TestCreateAndGet(t *testing.T) {
	s, a, _ := setup(t)
	c, err := s.Create(ctx, a, Input{Manufacturer: " Toyota ", Model: "Celica", Year: ptr(int64(1991)), MileageKm: ptr(80000.5), Fuel: "Benzin"})
	if err != nil {
		t.Fatal(err)
	}
	if c.ID == 0 || c.OwnerID != a || c.Manufacturer != "Toyota" || c.OdoUnit != "km" || c.PowerUnit != "PS" || *c.MileageKm != 80000.5 || c.CreatedAt == "" {
		t.Fatalf("unerwartetes Fahrzeug: %+v", c)
	}
	got, err := s.Get(ctx, a, c.ID)
	if err != nil || got.Model != "Celica" || *got.Year != 1991 {
		t.Fatalf("Get: %+v, %v", got, err)
	}
}

func TestListOnlyOwnCars(t *testing.T) {
	s, a, b := setup(t)
	s.Create(ctx, a, Input{Manufacturer: "VW", Model: "Golf"})
	s.Create(ctx, b, Input{Manufacturer: "Opel", Model: "Astra"})
	list, err := s.List(ctx, a)
	if err != nil || len(list) != 1 || list[0].Model != "Golf" {
		t.Fatalf("List: %+v, %v", list, err)
	}
}

func TestListEmptyIsNotNil(t *testing.T) {
	s, a, _ := setup(t)
	list, err := s.List(ctx, a)
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("leere Liste muss [] sein (nicht nil): %#v, %v", list, err)
	}
}

func TestForeignCarIsNotFound(t *testing.T) {
	s, a, b := setup(t)
	c, _ := s.Create(ctx, a, Input{Manufacturer: "VW", Model: "Golf"})
	if _, err := s.Get(ctx, b, c.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Get fremd: %v", err)
	}
	if _, err := s.Update(ctx, b, c.ID, Input{Manufacturer: "X", Model: "Y"}); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Update fremd: %v", err)
	}
	if err := s.Delete(ctx, b, c.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Delete fremd: %v", err)
	}
	if _, err := s.Get(ctx, a, 9999); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Get unbekannt: %v", err)
	}
}

func TestUpdateAndDelete(t *testing.T) {
	s, a, _ := setup(t)
	c, _ := s.Create(ctx, a, Input{Manufacturer: "VW", Model: "Golf"})
	u, err := s.Update(ctx, a, c.ID, Input{Manufacturer: "VW", Model: "Golf GTI", OdoUnit: "mi", TaxCents: ptr(int64(18000))})
	if err != nil || u.Model != "Golf GTI" || u.OdoUnit != "mi" || *u.TaxCents != 18000 {
		t.Fatalf("Update: %+v, %v", u, err)
	}
	if err := s.Delete(ctx, a, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, a, c.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("nach Delete: %v", err)
	}
}

func TestValidation(t *testing.T) {
	s, a, _ := setup(t)
	cases := map[string]Input{
		"ohne Modell":      {Manufacturer: "VW"},
		"Kraftstoff":       {Manufacturer: "VW", Model: "Golf", Fuel: "Kerosin"},
		"Tacho-Einheit":    {Manufacturer: "VW", Model: "Golf", OdoUnit: "furlong"},
		"Leistungseinheit": {Manufacturer: "VW", Model: "Golf", PowerUnit: "hp"},
		"Baujahr":          {Manufacturer: "VW", Model: "Golf", Year: ptr(int64(1700))},
		"negative Steuer":  {Manufacturer: "VW", Model: "Golf", TaxCents: ptr(int64(-1))},
		"negativer Tacho":  {Manufacturer: "VW", Model: "Golf", MileageKm: ptr(-5.0)},
		"Datumsformat":     {Manufacturer: "VW", Model: "Golf", PurchaseDate: ptr("28.11.2026")},
	}
	for name, in := range cases {
		_, err := s.Create(ctx, a, in)
		var ve apperr.ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("%s: erwartet ValidationError, bekommen %v", name, err)
		}
	}
}

func TestEmptyPurchaseDateBecomesNull(t *testing.T) {
	s, a, _ := setup(t)
	c, err := s.Create(ctx, a, Input{Manufacturer: "VW", Model: "Golf", PurchaseDate: ptr("")})
	if err != nil || c.PurchaseDate != nil {
		t.Fatalf("PurchaseDate: %v, %v", c.PurchaseDate, err)
	}
}

func TestUpdateKeepsUnrecordedDefault(t *testing.T) {
	s, a, _ := setup(t)
	in := Input{Manufacturer: "VW", Model: "Golf"}
	c, err := s.Create(ctx, a, in)
	if err != nil || c.UnrecordedDefault != "none" {
		t.Fatalf("Create: %+v, %v", c, err)
	}
	in.UnrecordedDefault = "due"
	if _, err := s.Update(ctx, a, c.ID, in); err != nil {
		t.Fatal(err)
	}
	in.UnrecordedDefault = ""
	got, err := s.Update(ctx, a, c.ID, in)
	if err != nil || got.UnrecordedDefault != "due" {
		t.Fatalf("Update: %q, %v", got.UnrecordedDefault, err)
	}
}
