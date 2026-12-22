package cars

import (
	"context"
	"database/sql"
	"errors"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

type Role int

const (
	RoleNone   Role = iota
	RoleShared      // Mitbenutzer (Phase 8)
	RoleOwner
)

// Store-Code muss Access aufrufen, bevor eine Transaktion geöffnet wird: Es gibt
// nur eine DB-Verbindung, ein verschachtelter Zugriff auf s.db innerhalb einer
// Transaktion oder einer rows-Schleife führt zum Deadlock.
type Store struct {
	db    *sql.DB
	Files uploads.Dir // Ablage der Fahrzeugbilder
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Access liefert die Rolle des Benutzers für ein Fahrzeug. Einzige Stelle für
// Zugriffsrechte: Phase 8 (Teilen) ergänzt hier car_shares. Fremde Fahrzeuge
// gelten als nicht vorhanden. Aufruf immer vor dem Öffnen einer Transaktion
// (siehe Store).
func (s *Store) Access(ctx context.Context, userID, carID int64) (Role, error) {
	var owner int64
	err := s.db.QueryRowContext(ctx, `SELECT owner_id FROM cars WHERE id = ?`, carID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return RoleNone, apperr.ErrNotFound
	}
	if err != nil {
		return RoleNone, err
	}
	if owner == userID {
		return RoleOwner, nil
	}
	return RoleNone, apperr.ErrNotFound
}

const columns = `id, owner_id, manufacturer, model, year, power_ps, power_unit, fuel, transmission,
	engine_ccm, mileage_km, odo_unit, plate, notes, tax_cents, insurance_cents, purchase_date,
	purchase_price_cents, unrecorded_default, created_at,
	(SELECT substr(a.file_name, 1, 16) FROM attachments a WHERE a.car_id = cars.id AND a.kind = 'car_image')`

type scanner interface{ Scan(dest ...any) error }

func scanCar(row scanner) (Car, error) {
	var c Car
	err := row.Scan(&c.ID, &c.OwnerID, &c.Manufacturer, &c.Model, &c.Year, &c.PowerPS, &c.PowerUnit,
		&c.Fuel, &c.Transmission, &c.EngineCCM, &c.MileageKm, &c.OdoUnit, &c.Plate, &c.Notes,
		&c.TaxCents, &c.InsuranceCents, &c.PurchaseDate, &c.PurchasePriceCents,
		&c.UnrecordedDefault, &c.CreatedAt, &c.ImageVersion)
	return c, err
}

// List filtert direkt nach owner_id und nicht über Access. Phase 8 (Teilen) muss
// diese Abfrage ebenfalls um geteilte Fahrzeuge erweitern.
func (s *Store) List(ctx context.Context, userID int64) ([]Car, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+columns+` FROM cars WHERE owner_id = ? ORDER BY manufacturer, model, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Car{} // nie nil: die API liefert [] statt null
	for rows.Next() {
		c, err := scanCar(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Get(ctx context.Context, userID, carID int64) (Car, error) {
	if _, err := s.Access(ctx, userID, carID); err != nil {
		return Car{}, err
	}
	return scanCar(s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM cars WHERE id = ?`, carID))
}

func (s *Store) Create(ctx context.Context, userID int64, in Input) (Car, error) {
	if err := in.Normalize(); err != nil {
		return Car{}, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO cars(owner_id, manufacturer, model, year, power_ps,
		power_unit, fuel, transmission, engine_ccm, mileage_km, odo_unit, plate, notes, tax_cents,
		insurance_cents, purchase_date, purchase_price_cents,
		unrecorded_default)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, in.Manufacturer, in.Model, in.Year, in.PowerPS, in.PowerUnit, in.Fuel, in.Transmission,
		in.EngineCCM, in.MileageKm, in.OdoUnit, in.Plate, in.Notes, in.TaxCents, in.InsuranceCents,
		in.PurchaseDate, in.PurchasePriceCents, in.UnrecordedDefault)
	if err != nil {
		return Car{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Car{}, err
	}
	return s.Get(ctx, userID, id)
}

func (s *Store) Update(ctx context.Context, userID, carID int64, in Input) (Car, error) {
	role, err := s.Access(ctx, userID, carID)
	if err != nil {
		return Car{}, err
	}
	if role != RoleOwner {
		return Car{}, apperr.ErrForbidden
	}
	// Fehlt das Feld (z. B. älterer Client), bleibt der gespeicherte Wert.
	if in.UnrecordedDefault == "" {
		cur, err := s.Get(ctx, userID, carID)
		if err != nil {
			return Car{}, err
		}
		in.UnrecordedDefault = cur.UnrecordedDefault
	}
	if err := in.Normalize(); err != nil {
		return Car{}, err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE cars SET manufacturer = ?, model = ?, year = ?, power_ps = ?,
		power_unit = ?, fuel = ?, transmission = ?, engine_ccm = ?, mileage_km = ?, odo_unit = ?,
		plate = ?, notes = ?, tax_cents = ?, insurance_cents = ?, purchase_date = ?,
		purchase_price_cents = ?, unrecorded_default = ? WHERE id = ?`,
		in.Manufacturer, in.Model, in.Year, in.PowerPS, in.PowerUnit, in.Fuel, in.Transmission,
		in.EngineCCM, in.MileageKm, in.OdoUnit, in.Plate, in.Notes, in.TaxCents, in.InsuranceCents,
		in.PurchaseDate, in.PurchasePriceCents, in.UnrecordedDefault, carID)
	if err != nil {
		return Car{}, err
	}
	return s.Get(ctx, userID, carID)
}

func (s *Store) Delete(ctx context.Context, userID, carID int64) error {
	role, err := s.Access(ctx, userID, carID)
	if err != nil {
		return err
	}
	if role != RoleOwner {
		return apperr.ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Die Datensätze verschwinden per Kaskade, die Dateien erst nach dem Commit.
	files, err := attachmentFiles(ctx, tx, carID)
	if err != nil {
		return err
	}
	// new_id 0 = "in v2 gelöscht": Ein erneuter v1-Import legt das Fahrzeug nicht
	// wieder an und hängt nichts an ein Fahrzeug, das diese ID später bekommt.
	if _, err := tx.ExecContext(ctx, `UPDATE import_map SET new_id = 0 WHERE kind = 'car' AND new_id = ?`, carID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cars WHERE id = ?`, carID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.Files.Remove(files...)
	return nil
}

func attachmentFiles(ctx context.Context, tx *sql.Tx, carID int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT file_name FROM attachments WHERE car_id = ?`, carID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}
