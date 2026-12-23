package fuel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/cars"
)

// MaxBatch ist die größte erlaubte Anzahl Zeilen eines Sammel-Imports.
const MaxBatch = 2000

// Store liest und schreibt Tankungen. Jede Operation prüft cars.Access, bevor
// eine Transaktion geöffnet wird (es gibt nur eine DB-Verbindung).
type Store struct {
	db   *sql.DB
	cars *cars.Store
}

func NewStore(db *sql.DB, c *cars.Store) *Store { return &Store{db: db, cars: c} }

const columns = `id, car_id, date, liters, price_cents, mileage_km, partial, missed, grade, station, notes`

type scanner interface{ Scan(dest ...any) error }

func scanRef(row scanner) (Refueling, error) {
	var r Refueling
	err := row.Scan(&r.ID, &r.CarID, &r.Date, &r.Liters, &r.PriceCents, &r.MileageKm, &r.Partial,
		&r.Missed, &r.Grade, &r.Station, &r.Notes)
	return r, err
}

func (s *Store) List(ctx context.Context, userID, carID int64) ([]Refueling, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+columns+` FROM refuelings WHERE car_id = ? ORDER BY date, mileage_km, id`, carID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Refueling{} // nie nil: die API liefert [] statt null
	for rows.Next() {
		r, err := scanRef(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) get(ctx context.Context, id int64) (Refueling, error) {
	r, err := scanRef(s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM refuelings WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Refueling{}, apperr.ErrNotFound
	}
	return r, err
}

// accessRef sucht die Tankung und prüft den Zugriff auf das zugehörige Fahrzeug.
func (s *Store) accessRef(ctx context.Context, userID, id int64) (Refueling, error) {
	r, err := s.get(ctx, id)
	if err != nil {
		return Refueling{}, err
	}
	if _, err := s.cars.Access(ctx, userID, r.CarID); err != nil {
		return Refueling{}, err
	}
	return r, nil
}

func (s *Store) Create(ctx context.Context, userID, carID int64, in Input) (Refueling, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return Refueling{}, err
	}
	if err := in.Normalize(); err != nil {
		return Refueling{}, err
	}
	key := in.Key
	in.Key = ""
	if err := cars.CheckKey(key); err != nil {
		return Refueling{}, err
	}
	var id int64 // 0 = schon übertragen
	err := s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO refuelings(car_id, date, liters, price_cents, mileage_km,
			partial, missed, grade, station, notes, idem_key) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''))
			ON CONFLICT(car_id, idem_key) DO NOTHING`,
			carID, in.Date, in.Liters, in.PriceCents, in.MileageKm, in.Partial, in.Missed, in.Grade, in.Station, in.Notes, key)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return Refueling{}, err
	}
	if id == 0 {
		return s.repeated(ctx, carID, key, in)
	}
	return s.get(ctx, id)
}

// repeated liefert die Tankung eines wiederholten Anlegens. Weichen die Werte
// ab (nach dem Senden offline bearbeitet), wird nichts stillschweigend verworfen.
func (s *Store) repeated(ctx context.Context, carID int64, key string, in Input) (Refueling, error) {
	r, err := scanRef(s.db.QueryRowContext(ctx,
		`SELECT `+columns+` FROM refuelings WHERE car_id = ? AND idem_key = ?`, carID, key))
	if err != nil {
		return Refueling{}, err
	}
	if r.Input != in {
		return Refueling{}, apperr.ConflictError{Msg: "Diese Tankung wurde schon mit anderen Werten übertragen. Bitte im Tankbuch prüfen."}
	}
	return r, nil
}

func (s *Store) Update(ctx context.Context, userID, id int64, in Input) (Refueling, error) {
	old, err := s.accessRef(ctx, userID, id)
	if err != nil {
		return Refueling{}, err
	}
	if err := in.Normalize(); err != nil {
		return Refueling{}, err
	}
	err = s.cars.Write(ctx, userID, old.CarID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE refuelings SET date = ?, liters = ?, price_cents = ?, mileage_km = ?,
			partial = ?, missed = ?, grade = ?, station = ?, notes = ? WHERE id = ?`,
			in.Date, in.Liters, in.PriceCents, in.MileageKm, in.Partial, in.Missed, in.Grade, in.Station, in.Notes, id)
		return err
	})
	if err != nil {
		return Refueling{}, err
	}
	return s.get(ctx, id)
}

func (s *Store) Delete(ctx context.Context, userID, id int64) error {
	old, err := s.accessRef(ctx, userID, id)
	if err != nil {
		return err
	}
	return s.cars.Write(ctx, userID, old.CarID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM refuelings WHERE id = ?`, id)
		return err
	})
}

// Batch legt alle Zeilen in einer Transaktion an. Ist eine Zeile ungültig,
// wird nichts gespeichert und die Fehlermeldung nennt die Zeilennummer (ab 1).
func (s *Store) Batch(ctx context.Context, userID, carID int64, items []Input) (int, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, apperr.Invalid("Keine Tankungen übergeben.")
	}
	if len(items) > MaxBatch {
		return 0, apperr.Invalid(fmt.Sprintf("Zu viele Zeilen: höchstens %d pro Import.", MaxBatch))
	}
	for i := range items {
		if err := items[i].Normalize(); err != nil {
			return 0, apperr.Invalid(fmt.Sprintf("Zeile %d: %s", i+1, err.Error()))
		}
	}
	err := s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO refuelings(car_id, date, liters, price_cents, mileage_km,
			partial, missed, grade, station, notes) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, in := range items {
			if _, err := stmt.ExecContext(ctx, carID, in.Date, in.Liters, in.PriceCents, in.MileageKm,
				in.Partial, in.Missed, in.Grade, in.Station, in.Notes); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(items), nil
}

// Stats berechnet die Statistik aus allen Tankungen des Fahrzeugs.
func (s *Store) Stats(ctx context.Context, userID, carID int64, view, rng, today string) (Stats, error) {
	if !ValidView(view) {
		return Stats{}, apperr.Invalid("Unbekannte Ansicht.")
	}
	if !ValidRange(rng) {
		return Stats{}, apperr.Invalid("Unbekannter Zeitraum.")
	}
	refs, err := s.List(ctx, userID, carID)
	if err != nil {
		return Stats{}, err
	}
	return Compute(refs, view, rng, today)
}
