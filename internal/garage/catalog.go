package garage

import (
	"context"
	"database/sql"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

const maxNumbers = 30

/* Teilekatalog */

type PartNumber struct {
	Brand  string `json:"brand"`
	Number string `json:"number"`
}

type CatalogInput struct {
	Name    string       `json:"name"`
	TypeID  *int64       `json:"typeId"`
	OEMNo   string       `json:"oemNo"`
	Notes   string       `json:"notes"`
	Numbers []PartNumber `json:"numbers"` // Alternativnummern
}

type CatalogPart struct {
	ID    int64 `json:"id"`
	CarID int64 `json:"carId"`
	CatalogInput
}

func (in *CatalogInput) normalize() error {
	in.Name, in.OEMNo, in.Notes = strings.TrimSpace(in.Name), strings.TrimSpace(in.OEMNo), strings.TrimSpace(in.Notes)
	numbers := []PartNumber{}
	for _, n := range in.Numbers {
		n.Brand, n.Number = strings.TrimSpace(n.Brand), strings.TrimSpace(n.Number)
		if n.Number == "" && n.Brand == "" {
			continue
		}
		if n.Number == "" {
			return apperr.Invalid("Zu jeder Alternative gehört eine Nummer.")
		}
		if tooLong(60, n.Brand) || tooLong(60, n.Number) {
			return apperr.Invalid("Eine Angabe ist zu lang.")
		}
		numbers = append(numbers, n)
	}
	in.Numbers = numbers
	switch {
	case in.Name == "":
		return apperr.Invalid("Bitte eine Bezeichnung angeben.")
	case tooLong(100, in.Name) || tooLong(60, in.OEMNo) || tooLong(500, in.Notes):
		return apperr.Invalid("Eine Angabe ist zu lang.")
	case len(in.Numbers) > maxNumbers:
		return apperr.Invalid("Zu viele Alternativnummern.")
	}
	return nil
}

// checkType: Die Wartungsart muss es für den Besitzer des Fahrzeugs geben.
func (s *Store) checkType(ctx context.Context, userID, carID int64, typeID *int64) error {
	if typeID == nil {
		return nil
	}
	car, err := s.cars.Get(ctx, userID, carID)
	if err != nil {
		return err
	}
	types, err := s.maint.Types(ctx, car.OwnerID)
	if err != nil {
		return err
	}
	for _, t := range types {
		if t.ID == *typeID {
			return nil
		}
	}
	return apperr.Invalid("Unbekannte Wartungsart.")
}

// target prüft den Zugriff: auf den Datensatz id oder (id 0) auf das Fahrzeug.
func (s *Store) target(ctx context.Context, userID, carID, id int64, table string) (int64, error) {
	if id != 0 {
		return s.owned(ctx, userID, id, table)
	}
	_, err := s.cars.Access(ctx, userID, carID)
	return carID, err
}

func scanCatalogPart(r scanner) (CatalogPart, error) {
	p := CatalogPart{CatalogInput: CatalogInput{Numbers: []PartNumber{}}}
	err := r.Scan(&p.ID, &p.CarID, &p.Name, &p.TypeID, &p.OEMNo, &p.Notes)
	return p, err
}

// Catalog liefert den Teilekatalog eines Fahrzeugs, nach Namen sortiert.
func (s *Store) Catalog(ctx context.Context, userID, carID int64) ([]CatalogPart, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return nil, err
	}
	parts, err := list(ctx, s.db, scanCatalogPart, `SELECT id, car_id, name, type_id, oem_no, notes FROM catalog_parts
		WHERE car_id = ? ORDER BY lower(name), id`, carID)
	if err != nil {
		return nil, err
	}
	type row struct {
		part int64
		PartNumber
	}
	numbers, err := list(ctx, s.db, func(r scanner) (row, error) {
		var n row
		err := r.Scan(&n.part, &n.Brand, &n.Number)
		return n, err
	}, `SELECT n.part_id, n.brand, n.number FROM catalog_part_numbers n JOIN catalog_parts p ON p.id = n.part_id
		WHERE p.car_id = ? ORDER BY n.id`, carID)
	if err != nil {
		return nil, err
	}
	index := make(map[int64]int, len(parts))
	for i, p := range parts {
		index[p.ID] = i
	}
	for _, n := range numbers {
		i, ok := index[n.part]
		if !ok {
			continue // Teil kam zwischen den beiden Abfragen dazu
		}
		p := &parts[i]
		p.Numbers = append(p.Numbers, n.PartNumber)
	}
	return parts, nil
}

// SaveCatalogPart legt ein Teil an (id 0) oder ersetzt es samt Nummern.
func (s *Store) SaveCatalogPart(ctx context.Context, userID, carID, id int64, in CatalogInput) (CatalogPart, error) {
	carID, err := s.target(ctx, userID, carID, id, "catalog_parts")
	if err != nil {
		return CatalogPart{}, err
	}
	if err := in.normalize(); err != nil {
		return CatalogPart{}, err
	}
	if err := s.checkType(ctx, userID, carID, in.TypeID); err != nil {
		return CatalogPart{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CatalogPart{}, err
	}
	defer tx.Rollback()
	if id, err = writePart(ctx, tx, carID, id, in); err != nil {
		return CatalogPart{}, err
	}
	return CatalogPart{ID: id, CarID: carID, CatalogInput: in}, tx.Commit()
}

func writePart(ctx context.Context, tx *sql.Tx, carID, id int64, in CatalogInput) (int64, error) {
	if id == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO catalog_parts(car_id, name, type_id, oem_no, notes) VALUES(?, ?, ?, ?, ?)`,
			carID, in.Name, in.TypeID, in.OEMNo, in.Notes)
		if err != nil {
			return 0, err
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE catalog_parts SET name = ?, type_id = ?, oem_no = ?, notes = ? WHERE id = ?`,
			in.Name, in.TypeID, in.OEMNo, in.Notes, id); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM catalog_part_numbers WHERE part_id = ?`, id); err != nil {
			return 0, err
		}
	}
	for _, n := range in.Numbers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO catalog_part_numbers(part_id, brand, number) VALUES(?, ?, ?)`,
			id, n.Brand, n.Number); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func (s *Store) DeleteCatalogPart(ctx context.Context, userID, id int64) error {
	return s.remove(ctx, userID, id, "catalog_parts")
}

/* Einkaufsliste */

type ShoppingInput struct {
	Name   string `json:"name"`
	PartNo string `json:"partNo"`
	Done   bool   `json:"done"`
	TypeID *int64 `json:"typeId"`
}

type ShoppingItem struct {
	ID    int64 `json:"id"`
	CarID int64 `json:"carId"`
	ShoppingInput
}

func (in *ShoppingInput) normalize() error {
	in.Name, in.PartNo = strings.TrimSpace(in.Name), strings.TrimSpace(in.PartNo)
	switch {
	case in.Name == "":
		return apperr.Invalid("Bitte ein Teil oder Material angeben.")
	case tooLong(100, in.Name) || tooLong(60, in.PartNo):
		return apperr.Invalid("Eine Angabe ist zu lang.")
	}
	return nil
}

// Shopping liefert die Einkaufsliste, Offenes zuerst.
func (s *Store) Shopping(ctx context.Context, userID, carID int64) ([]ShoppingItem, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return nil, err
	}
	return list(ctx, s.db, func(r scanner) (ShoppingItem, error) {
		var i ShoppingItem
		err := r.Scan(&i.ID, &i.CarID, &i.Name, &i.PartNo, &i.Done, &i.TypeID)
		return i, err
	}, `SELECT id, car_id, name, part_no, done, type_id FROM shopping_items WHERE car_id = ? ORDER BY done, id`, carID)
}

func (s *Store) SaveShopping(ctx context.Context, userID, carID, id int64, in ShoppingInput) (ShoppingItem, error) {
	carID, err := s.target(ctx, userID, carID, id, "shopping_items")
	if err != nil {
		return ShoppingItem{}, err
	}
	if err := in.normalize(); err != nil {
		return ShoppingItem{}, err
	}
	if err := s.checkType(ctx, userID, carID, in.TypeID); err != nil {
		return ShoppingItem{}, err
	}
	id, err = s.write(ctx, id,
		`INSERT INTO shopping_items(name, part_no, done, type_id, car_id) VALUES(?, ?, ?, ?, ?)`,
		`UPDATE shopping_items SET name = ?, part_no = ?, done = ?, type_id = ? WHERE id = ?`,
		[]any{in.Name, in.PartNo, in.Done, in.TypeID}, carID)
	if err != nil {
		return ShoppingItem{}, err
	}
	return ShoppingItem{ID: id, CarID: carID, ShoppingInput: in}, nil
}

func (s *Store) DeleteShopping(ctx context.Context, userID, id int64) error {
	return s.remove(ctx, userID, id, "shopping_items")
}

// ClearShopping entfernt die abgehakten Einträge eines Fahrzeugs.
func (s *Store) ClearShopping(ctx context.Context, userID, carID int64) error {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM shopping_items WHERE car_id = ? AND done = 1`, carID)
	return err
}
