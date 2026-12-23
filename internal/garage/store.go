package garage

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/dates"
	"github.com/TigerKnight555/Pistonary/internal/maint"
)

// Store prüft den Fahrzeugzugriff, bevor gelesen oder geschrieben wird; alle
// Zeilen werden vollständig gelesen, bevor die nächste Abfrage beginnt.
type Store struct {
	db    *sql.DB
	cars  *cars.Store
	maint *maint.Store
}

func NewStore(db *sql.DB, c *cars.Store, m *maint.Store) *Store {
	return &Store{db: db, cars: c, maint: m}
}

type scanner interface{ Scan(dest ...any) error }

func list[T any](ctx context.Context, db *sql.DB, scan func(scanner) (T, error), q string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{} // nie nil: die API liefert [] statt null
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// owned prüft den Zugriff auf das Fahrzeug des Datensatzes id aus table.
func (s *Store) owned(ctx context.Context, userID, id int64, table string) (int64, error) {
	var carID int64
	err := s.db.QueryRowContext(ctx, `SELECT car_id FROM `+table+` WHERE id = ?`, id).Scan(&carID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, apperr.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	_, err = s.cars.Access(ctx, userID, carID)
	return carID, err
}

func (s *Store) remove(ctx context.Context, userID, id int64, table string) error {
	carID, err := s.owned(ctx, userID, id, table)
	if err != nil {
		return err
	}
	return s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id)
		return err
	})
}

// write fügt ein (id 0) oder ändert und liefert die ID.
func write(ctx context.Context, tx *sql.Tx, id int64, insert, update string, args []any, carID int64) (int64, error) {
	if id != 0 {
		_, err := tx.ExecContext(ctx, update, append(args, id)...)
		return id, err
	}
	res, err := tx.ExecContext(ctx, insert, append(args, carID)...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

/* Reifensätze */

const tireColumns = `id, car_id, name, season, size, brand, dot, tread_mm, tread_date, storage, km_before, notes`

func scanTire(r scanner) (TireSet, error) {
	var t TireSet
	err := r.Scan(&t.ID, &t.CarID, &t.Name, &t.Season, &t.Size, &t.Brand, &t.DOT, &t.TreadMM, &t.TreadDate,
		&t.Storage, &t.KmBefore, &t.Notes)
	return t, err
}

// Tires liefert die Reifensätze samt berechneter Angaben.
func (s *Store) Tires(ctx context.Context, userID, carID int64, today string) (TireOverview, error) {
	car, err := s.cars.Get(ctx, userID, carID)
	if err != nil {
		return TireOverview{}, err
	}
	sets, err := list(ctx, s.db, scanTire, `SELECT `+tireColumns+` FROM tire_sets WHERE car_id = ?
		ORDER BY season, name, id`, carID)
	if err != nil {
		return TireOverview{}, err
	}
	visits, err := s.maint.Visits(ctx, userID, carID)
	if err != nil {
		return TireOverview{}, err
	}
	points, _, err := s.maint.Readings(ctx, userID, carID)
	if err != nil {
		return TireOverview{}, err
	}
	current := maint.CurrentMileage(maint.CarFacts{MileageKm: car.MileageKm}, points)
	return Derive(sets, visits, current, today), nil
}

// SaveTire legt einen Satz an (id 0, dann zählt carID) oder ändert ihn.
func (s *Store) SaveTire(ctx context.Context, userID, carID, id int64, in TireInput, today string) (TireSet, error) {
	var err error
	if id != 0 {
		carID, err = s.owned(ctx, userID, id, "tire_sets")
	} else {
		_, err = s.cars.Access(ctx, userID, carID)
	}
	if err != nil {
		return TireSet{}, err
	}
	if err := in.normalize(today); err != nil {
		return TireSet{}, err
	}
	err = s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		id, err = writeTire(ctx, tx, carID, id, in)
		return err
	})
	if err != nil {
		return TireSet{}, err
	}
	o, err := s.Tires(ctx, userID, carID, today)
	if err != nil {
		return TireSet{}, err
	}
	i := slices.IndexFunc(o.Sets, func(t TireSet) bool { return t.ID == id })
	if i < 0 {
		return TireSet{}, apperr.ErrNotFound
	}
	return o.Sets[i], nil
}

// writeTire speichert den Satz; eine korrigierte Saison gilt in derselben
// Transaktion auch für seine Reifenwechsel.
func writeTire(ctx context.Context, tx *sql.Tx, carID, id int64, in TireInput) (int64, error) {
	args := []any{in.Name, in.Season, in.Size, in.Brand, in.DOT, in.TreadMM, in.TreadDate, in.Storage, in.KmBefore, in.Notes}
	if id == 0 {
		return write(ctx, tx, 0, `INSERT INTO tire_sets(name, season, size, brand, dot, tread_mm, tread_date,
			storage, km_before, notes, car_id) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, "", args, carID)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tire_sets SET name = ?, season = ?, size = ?, brand = ?, dot = ?,
		tread_mm = ?, tread_date = ?, storage = ?, km_before = ?, notes = ? WHERE id = ?`, append(args, id)...); err != nil {
		return 0, err
	}
	_, err := tx.ExecContext(ctx, `UPDATE visit_items SET tire_season = ? WHERE tire_set_id = ?
		AND type_id IN (SELECT id FROM maintenance_types WHERE key = ? AND user_id IS NULL)`,
		in.Season, id, maint.KeyTireChange)
	return id, err
}

// DeleteTire entfernt den Satz; die Reifenwechsel behalten ihre Saison.
func (s *Store) DeleteTire(ctx context.Context, userID, id int64) error {
	return s.remove(ctx, userID, id, "tire_sets")
}

/* Ausstattung */

type EquipmentInput struct {
	Name  string `json:"name"`
	State string `json:"state"` // original, retrofit, removed
	Note  string `json:"note"`
}

type Equipment struct {
	ID    int64 `json:"id"`
	CarID int64 `json:"carId"`
	EquipmentInput
}

func (in *EquipmentInput) normalize() error {
	in.Name, in.Note = strings.TrimSpace(in.Name), strings.TrimSpace(in.Note)
	if in.State == "" {
		in.State = "original"
	}
	switch {
	case in.Name == "":
		return apperr.Invalid("Bitte eine Bezeichnung angeben.")
	case tooLong(100, in.Name) || tooLong(500, in.Note):
		return apperr.Invalid("Eine Angabe ist zu lang.")
	case in.State != "original" && in.State != "retrofit" && in.State != "removed":
		return apperr.Invalid("Unbekannter Zustand.")
	}
	return nil
}

const equipmentColumns = `id, car_id, name, state, note`

func scanEquipment(r scanner) (Equipment, error) {
	var e Equipment
	err := r.Scan(&e.ID, &e.CarID, &e.Name, &e.State, &e.Note)
	return e, err
}

func (s *Store) Equipment(ctx context.Context, userID, carID int64) ([]Equipment, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return nil, err
	}
	return list(ctx, s.db, scanEquipment, `SELECT `+equipmentColumns+` FROM car_equipment WHERE car_id = ?
		ORDER BY name_key, id`, carID)
}

func (s *Store) SaveEquipment(ctx context.Context, userID, carID, id int64, in EquipmentInput) (Equipment, error) {
	var err error
	if id != 0 {
		carID, err = s.owned(ctx, userID, id, "car_equipment")
	} else {
		_, err = s.cars.Access(ctx, userID, carID)
	}
	if err != nil {
		return Equipment{}, err
	}
	if err := in.normalize(); err != nil {
		return Equipment{}, err
	}
	key := strings.ToLower(in.Name)
	err = s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM car_equipment WHERE car_id = ? AND name_key = ? AND id <> ?`,
			carID, key, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return apperr.Invalid("Diese Ausstattung ist schon erfasst.")
		}
		id, err = write(ctx, tx, id,
			`INSERT INTO car_equipment(name, name_key, state, note, car_id) VALUES(?, ?, ?, ?, ?)`,
			`UPDATE car_equipment SET name = ?, name_key = ?, state = ?, note = ? WHERE id = ?`,
			[]any{in.Name, key, in.State, in.Note}, carID)
		return err
	})
	if err != nil {
		return Equipment{}, err
	}
	return Equipment{ID: id, CarID: carID, EquipmentInput: in}, nil
}

func (s *Store) DeleteEquipment(ctx context.Context, userID, id int64) error {
	return s.remove(ctx, userID, id, "car_equipment")
}

/* Fahrzeugwert */

type ValuationInput struct {
	Date       string `json:"date"`
	ValueCents *int64 `json:"valueCents"`
	Source     string `json:"source"`
}

type Valuation struct {
	ID    int64 `json:"id"`
	CarID int64 `json:"carId"`
	ValuationInput
}

func (in *ValuationInput) normalize() error {
	in.Date, in.Source = strings.TrimSpace(in.Date), strings.TrimSpace(in.Source)
	switch {
	case in.ValueCents == nil || *in.ValueCents < 0:
		return apperr.Invalid("Bitte einen Wert ab 0 € angeben.")
	case tooLong(200, in.Source):
		return apperr.Invalid("Die Quelle darf höchstens 200 Zeichen lang sein.")
	}
	return dates.Check("Das Datum", in.Date, dates.NextYear)
}

func scanValuation(r scanner) (Valuation, error) {
	var v Valuation
	err := r.Scan(&v.ID, &v.CarID, &v.Date, &v.ValueCents, &v.Source)
	return v, err
}

// Valuations liefert die Wertangaben, neueste zuerst.
func (s *Store) Valuations(ctx context.Context, userID, carID int64) ([]Valuation, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return nil, err
	}
	return list(ctx, s.db, scanValuation, `SELECT id, car_id, date, value_cents, source FROM car_valuations
		WHERE car_id = ? ORDER BY date DESC, id DESC`, carID)
}

func (s *Store) SaveValuation(ctx context.Context, userID, carID, id int64, in ValuationInput) (Valuation, error) {
	var err error
	if id != 0 {
		carID, err = s.owned(ctx, userID, id, "car_valuations")
	} else {
		_, err = s.cars.Access(ctx, userID, carID)
	}
	if err != nil {
		return Valuation{}, err
	}
	if err := in.normalize(); err != nil {
		return Valuation{}, err
	}
	err = s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		id, err = write(ctx, tx, id,
			`INSERT INTO car_valuations(date, value_cents, source, car_id) VALUES(?, ?, ?, ?)`,
			`UPDATE car_valuations SET date = ?, value_cents = ?, source = ? WHERE id = ?`,
			[]any{in.Date, in.ValueCents, in.Source}, carID)
		return err
	})
	if err != nil {
		return Valuation{}, err
	}
	return Valuation{ID: id, CarID: carID, ValuationInput: in}, nil
}

func (s *Store) DeleteValuation(ctx context.Context, userID, id int64) error {
	return s.remove(ctx, userID, id, "car_valuations")
}
