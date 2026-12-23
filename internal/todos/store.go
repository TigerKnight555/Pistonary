package todos

import (
	"context"
	"database/sql"
	"errors"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/cars"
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

const selectTodos = `SELECT d.id, d.car_id, d.title, d.type_id, d.until, d.notes, COALESCE(t.label, ''), d.created_at
	FROM todos d LEFT JOIN maintenance_types t ON t.id = d.type_id `

type scanner interface{ Scan(dest ...any) error }

func scan(r scanner) (Todo, error) {
	var t Todo
	err := r.Scan(&t.ID, &t.CarID, &t.Title, &t.TypeID, &t.Until, &t.Notes, &t.TypeLabel, &t.CreatedAt)
	return t, err
}

// List liefert die Vormerkungen: nach Termin (ohne Termin zuletzt), dann nach Anlage.
func (s *Store) List(ctx context.Context, userID, carID int64) ([]Todo, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, selectTodos+`WHERE d.car_id = ?
		ORDER BY d.until IS NULL, d.until, d.created_at, d.id`, carID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Todo{}
	for rows.Next() {
		t, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) get(ctx context.Context, id int64) (Todo, error) {
	t, err := scan(s.db.QueryRowContext(ctx, selectTodos+`WHERE d.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Todo{}, apperr.ErrNotFound
	}
	return t, err
}

// access liefert die Vormerkung, sofern der Benutzer Zugriff auf das Fahrzeug hat.
func (s *Store) access(ctx context.Context, userID, id int64) (Todo, error) {
	t, err := s.get(ctx, id)
	if err != nil {
		return Todo{}, err
	}
	if _, err := s.cars.Access(ctx, userID, t.CarID); err != nil {
		return Todo{}, err
	}
	return t, nil
}

// check prüft Zugriff und Eingabe. Die Wartungsart wird erst beim Schreiben
// geprüft (selectable).
func (s *Store) check(ctx context.Context, userID, carID int64, in *Input) error {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return err
	}
	return in.Normalize()
}

// selectable: erlaubt sind die am Fahrzeug wählbaren Wartungsarten.
func selectable(ctx context.Context, tx *sql.Tx, userID, carID int64, typeID *int64) error {
	if typeID == nil {
		return nil
	}
	ok, err := cars.Selectable(ctx, tx, userID, carID, *typeID)
	if err == nil && !ok {
		return apperr.Invalid("Unbekannte Wartungsart.")
	}
	return err
}

func (s *Store) Create(ctx context.Context, userID, carID int64, in Input) (Todo, error) {
	if err := s.check(ctx, userID, carID, &in); err != nil {
		return Todo{}, err
	}
	var id int64
	err := s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		if err := selectable(ctx, tx, userID, carID, in.TypeID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO todos(car_id, title, type_id, until, notes) VALUES(?, ?, ?, ?, ?)`,
			carID, in.Title, in.TypeID, in.Until, in.Notes)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return Todo{}, err
	}
	return s.get(ctx, id)
}

func (s *Store) Update(ctx context.Context, userID, id int64, in Input) (Todo, error) {
	old, err := s.access(ctx, userID, id)
	if err != nil {
		return Todo{}, err
	}
	if err := s.check(ctx, userID, old.CarID, &in); err != nil {
		return Todo{}, err
	}
	if err := s.cars.Write(ctx, userID, old.CarID, func(tx *sql.Tx) error {
		if err := selectable(ctx, tx, userID, old.CarID, in.TypeID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE todos SET title = ?, type_id = ?, until = ?, notes = ? WHERE id = ?`,
			in.Title, in.TypeID, in.Until, in.Notes, id)
		return err
	}); err != nil {
		return Todo{}, err
	}
	return s.get(ctx, id)
}

func (s *Store) Delete(ctx context.Context, userID, id int64) error {
	old, err := s.access(ctx, userID, id)
	if err != nil {
		return err
	}
	return s.cars.Write(ctx, userID, old.CarID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM todos WHERE id = ?`, id)
		return err
	})
}
