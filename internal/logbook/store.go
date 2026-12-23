package logbook

import (
	"context"
	"database/sql"
	"errors"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/cars"
)

// Store prüft den Fahrzeugzugriff, bevor gelesen oder geschrieben wird; alle
// Zeilen werden vollständig gelesen, bevor die nächste Abfrage beginnt.
type Store struct {
	db   *sql.DB
	cars *cars.Store
}

func NewStore(db *sql.DB, c *cars.Store) *Store { return &Store{db: db, cars: c} }

type scanner interface{ Scan(dest ...any) error }

const selectEvents = `SELECT id, car_id, title, type, date, mileage_km, cost_cents, description, notes, created_at
	FROM events `

func scanEvent(r scanner) (Event, error) {
	var e Event
	err := r.Scan(&e.ID, &e.CarID, &e.Title, &e.Type, &e.Date, &e.MileageKm, &e.CostCents, &e.Description, &e.Notes, &e.CreatedAt)
	return e, err
}

const selectExpenses = `SELECT id, car_id, date, description, category, amount_cents, notes, created_at
	FROM expenses `

func scanExpense(r scanner) (Expense, error) {
	var e Expense
	err := r.Scan(&e.ID, &e.CarID, &e.Date, &e.Description, &e.Category, &e.AmountCents, &e.Notes, &e.CreatedAt)
	return e, err
}

func list[T any](ctx context.Context, db *sql.DB, scan func(scanner) (T, error), query string, arg int64) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func one[T any](ctx context.Context, db *sql.DB, scan func(scanner) (T, error), query string, id int64) (T, error) {
	v, err := scan(db.QueryRowContext(ctx, query, id))
	if errors.Is(err, sql.ErrNoRows) {
		return v, apperr.ErrNotFound
	}
	return v, err
}

// exec ändert Einträge des Fahrzeugs (siehe cars.Store.Write).
func (s *Store) exec(ctx context.Context, userID, carID int64, query string, args ...any) error {
	return s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, query, args...)
		return err
	})
}

// insert legt einen Eintrag am Fahrzeug an und liefert seine ID.
func (s *Store) insert(ctx context.Context, userID, carID int64, query string, args ...any) (id int64, err error) {
	err = s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	return id, err
}

// Events liefert die Ereignisse eines Fahrzeugs, neueste zuerst.
func (s *Store) Events(ctx context.Context, userID, carID int64) ([]Event, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return nil, err
	}
	return list(ctx, s.db, scanEvent, selectEvents+`WHERE car_id = ? ORDER BY date DESC, id DESC`, carID)
}

// Expenses liefert die sonstigen Kosten eines Fahrzeugs, neueste zuerst.
func (s *Store) Expenses(ctx context.Context, userID, carID int64) ([]Expense, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return nil, err
	}
	return list(ctx, s.db, scanExpense, selectExpenses+`WHERE car_id = ? ORDER BY date DESC, id DESC`, carID)
}

func (s *Store) event(ctx context.Context, id int64) (Event, error) {
	return one(ctx, s.db, scanEvent, selectEvents+`WHERE id = ?`, id)
}

func (s *Store) expense(ctx context.Context, id int64) (Expense, error) {
	return one(ctx, s.db, scanExpense, selectExpenses+`WHERE id = ?`, id)
}

func (s *Store) CreateEvent(ctx context.Context, userID, carID int64, in EventInput) (Event, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return Event{}, err
	}
	if err := in.Normalize(); err != nil {
		return Event{}, err
	}
	id, err := s.insert(ctx, userID, carID, `INSERT INTO events(car_id, title, type, date, mileage_km, cost_cents, description, notes)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, carID, in.Title, in.Type, in.Date, in.MileageKm, in.CostCents, in.Description, in.Notes)
	if err != nil {
		return Event{}, err
	}
	return s.event(ctx, id)
}

// eventAccess liefert das Ereignis, sofern der Benutzer Zugriff auf das Fahrzeug hat.
func (s *Store) eventAccess(ctx context.Context, userID, id int64) (Event, error) {
	e, err := s.event(ctx, id)
	if err != nil {
		return Event{}, err
	}
	if _, err := s.cars.Access(ctx, userID, e.CarID); err != nil {
		return Event{}, err
	}
	return e, nil
}

func (s *Store) UpdateEvent(ctx context.Context, userID, id int64, in EventInput) (Event, error) {
	old, err := s.eventAccess(ctx, userID, id)
	if err != nil {
		return Event{}, err
	}
	if err := in.Normalize(); err != nil {
		return Event{}, err
	}
	if err := s.exec(ctx, userID, old.CarID, `UPDATE events SET title = ?, type = ?, date = ?, mileage_km = ?, cost_cents = ?,
		description = ?, notes = ? WHERE id = ?`,
		in.Title, in.Type, in.Date, in.MileageKm, in.CostCents, in.Description, in.Notes, id); err != nil {
		return Event{}, err
	}
	return s.event(ctx, id)
}

func (s *Store) DeleteEvent(ctx context.Context, userID, id int64) error {
	old, err := s.eventAccess(ctx, userID, id)
	if err != nil {
		return err
	}
	return s.exec(ctx, userID, old.CarID, `DELETE FROM events WHERE id = ?`, id)
}

func (s *Store) CreateExpense(ctx context.Context, userID, carID int64, in ExpenseInput) (Expense, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return Expense{}, err
	}
	if err := in.Normalize(); err != nil {
		return Expense{}, err
	}
	id, err := s.insert(ctx, userID, carID, `INSERT INTO expenses(car_id, date, description, category, amount_cents, notes)
		VALUES(?, ?, ?, ?, ?, ?)`, carID, in.Date, in.Description, in.Category, in.AmountCents, in.Notes)
	if err != nil {
		return Expense{}, err
	}
	return s.expense(ctx, id)
}

func (s *Store) expenseAccess(ctx context.Context, userID, id int64) (Expense, error) {
	e, err := s.expense(ctx, id)
	if err != nil {
		return Expense{}, err
	}
	if _, err := s.cars.Access(ctx, userID, e.CarID); err != nil {
		return Expense{}, err
	}
	return e, nil
}

func (s *Store) UpdateExpense(ctx context.Context, userID, id int64, in ExpenseInput) (Expense, error) {
	old, err := s.expenseAccess(ctx, userID, id)
	if err != nil {
		return Expense{}, err
	}
	if err := in.Normalize(); err != nil {
		return Expense{}, err
	}
	if err := s.exec(ctx, userID, old.CarID, `UPDATE expenses SET date = ?, description = ?, category = ?, amount_cents = ?,
		notes = ? WHERE id = ?`, in.Date, in.Description, in.Category, in.AmountCents, in.Notes, id); err != nil {
		return Expense{}, err
	}
	return s.expense(ctx, id)
}

func (s *Store) DeleteExpense(ctx context.Context, userID, id int64) error {
	old, err := s.expenseAccess(ctx, userID, id)
	if err != nil {
		return err
	}
	return s.exec(ctx, userID, old.CarID, `DELETE FROM expenses WHERE id = ?`, id)
}
