package todos

import (
	"context"
	"database/sql"
	"errors"
	"slices"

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

// check prüft die Eingabe; erlaubt sind die am Fahrzeug wählbaren Wartungsarten.
func (s *Store) check(ctx context.Context, userID, carID int64, in *Input) error {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return err
	}
	if err := in.Normalize(); err != nil {
		return err
	}
	if in.TypeID == nil {
		return nil
	}
	types, err := s.maint.CarTypes(ctx, userID, carID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(types, func(t maint.Type) bool { return t.ID == *in.TypeID }) {
		return apperr.Invalid("Unbekannte Wartungsart.")
	}
	return nil
}

func (s *Store) Create(ctx context.Context, userID, carID int64, in Input) (Todo, error) {
	if err := s.check(ctx, userID, carID, &in); err != nil {
		return Todo{}, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO todos(car_id, title, type_id, until, notes) VALUES(?, ?, ?, ?, ?)`,
		carID, in.Title, in.TypeID, in.Until, in.Notes)
	if err != nil {
		return Todo{}, err
	}
	id, err := res.LastInsertId()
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
	if _, err := s.db.ExecContext(ctx, `UPDATE todos SET title = ?, type_id = ?, until = ?, notes = ? WHERE id = ?`,
		in.Title, in.TypeID, in.Until, in.Notes, id); err != nil {
		return Todo{}, err
	}
	return s.get(ctx, id)
}

func (s *Store) Delete(ctx context.Context, userID, id int64) error {
	if _, err := s.access(ctx, userID, id); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM todos WHERE id = ?`, id)
	return err
}
