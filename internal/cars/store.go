package cars

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

type Role int

const (
	RoleNone   Role = iota
	RoleShared      // Mitbenutzer (car_shares)
	RoleOwner
)

// Store-Code muss Access aufrufen, bevor eine Transaktion geöffnet wird: Es gibt
// nur eine DB-Verbindung, ein verschachtelter Zugriff auf s.db innerhalb einer
// Transaktion oder einer rows-Schleife führt zum Deadlock. Schreibzugriffe auf
// Einträge geteilter Fahrzeuge prüfen in der Transaktion erneut (Write).
type Store struct {
	db    *sql.DB
	Files uploads.Dir // Ablage der Bilder und Belege
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Access liefert die Rolle des Benutzers für ein Fahrzeug. Einzige Stelle für
// Zugriffsrechte. Fremde Fahrzeuge
// gelten als nicht vorhanden. Aufruf immer vor dem Öffnen einer Transaktion
// (siehe Store).
func (s *Store) Access(ctx context.Context, userID, carID int64) (Role, error) {
	return access(ctx, s.db, userID, carID)
}

func access(ctx context.Context, q querier, userID, carID int64) (Role, error) {
	var owner int64
	var shared bool
	err := q.QueryRowContext(ctx, `SELECT owner_id, EXISTS(SELECT 1 FROM car_shares WHERE car_id = cars.id AND user_id = ?)
		FROM cars WHERE id = ?`, userID, carID).Scan(&owner, &shared)
	if errors.Is(err, sql.ErrNoRows) {
		return RoleNone, apperr.ErrNotFound
	}
	if err != nil {
		return RoleNone, err
	}
	if owner == userID {
		return RoleOwner, nil
	}
	if shared {
		return RoleShared, nil
	}
	return RoleNone, apperr.ErrNotFound
}

const columns = `id, owner_id, manufacturer, model, year, power_ps, power_unit, fuel, transmission,
	engine_ccm, mileage_km, odo_unit, plate, notes, tax_cents, insurance_cents, purchase_date,
	purchase_price_cents, unrecorded_default, created_at,
	vin, model_code, engine_code, color_code, color_name, vin_data, vin_fetched_at, catalog_url,
	(SELECT substr(a.file_name, 1, 16) FROM attachments a WHERE a.car_id = cars.id AND a.kind = 'car_image'),
	(SELECT name FROM users u WHERE u.id = cars.owner_id),
	(SELECT COUNT(*) FROM car_shares cs WHERE cs.car_id = cars.id)`

type scanner interface{ Scan(dest ...any) error }

func scanCar(row scanner, userID int64) (Car, error) {
	var c Car
	var shares int
	var vinData sql.NullString
	err := row.Scan(&c.ID, &c.OwnerID, &c.Manufacturer, &c.Model, &c.Year, &c.PowerPS, &c.PowerUnit,
		&c.Fuel, &c.Transmission, &c.EngineCCM, &c.MileageKm, &c.OdoUnit, &c.Plate, &c.Notes,
		&c.TaxCents, &c.InsuranceCents, &c.PurchaseDate, &c.PurchasePriceCents,
		&c.UnrecordedDefault, &c.CreatedAt, &c.VIN, &c.ModelCode, &c.EngineCode, &c.ColorCode, &c.ColorName,
		&vinData, &c.VinFetchedAt, &c.CatalogURL, &c.ImageVersion, &c.OwnerName, &shares)
	c.Role = "member"
	if c.OwnerID == userID {
		c.Role, c.SharedCount = "owner", &shares
	}
	if vinData.Valid && json.Valid([]byte(vinData.String)) {
		c.VinData = json.RawMessage(vinData.String)
	}
	return c, err
}

// List liefert eigene und mit dem Benutzer geteilte Fahrzeuge. Sie filtert selbst
// und muss zu Access passen.
func (s *Store) List(ctx context.Context, userID int64) ([]Car, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+columns+` FROM cars WHERE owner_id = ?1 OR id IN (SELECT car_id FROM car_shares WHERE user_id = ?1)
		ORDER BY manufacturer, model, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Car{} // nie nil: die API liefert [] statt null
	for rows.Next() {
		c, err := scanCar(rows, userID)
		if err != nil {
			return nil, err
		}
		c.VinData = nil // nur beim einzelnen Fahrzeug
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Get(ctx context.Context, userID, carID int64) (Car, error) {
	if _, err := s.Access(ctx, userID, carID); err != nil {
		return Car{}, err
	}
	c, err := scanCar(s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM cars WHERE id = ?`, carID), userID)
	if errors.Is(err, sql.ErrNoRows) {
		return Car{}, apperr.ErrNotFound // inzwischen gelöscht
	}
	return c, err
}

func (s *Store) Create(ctx context.Context, userID int64, in Input) (Car, error) {
	if err := in.Normalize(); err != nil {
		return Car{}, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO cars(owner_id, manufacturer, model, year, power_ps,
		power_unit, fuel, transmission, engine_ccm, mileage_km, odo_unit, plate, notes, tax_cents,
		insurance_cents, purchase_date, purchase_price_cents,
		unrecorded_default, vin, model_code, engine_code, color_code, color_name, catalog_url)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, in.Manufacturer, in.Model, in.Year, in.PowerPS, in.PowerUnit, in.Fuel, in.Transmission,
		in.EngineCCM, in.MileageKm, in.OdoUnit, in.Plate, in.Notes, in.TaxCents, in.InsuranceCents,
		in.PurchaseDate, in.PurchasePriceCents, in.UnrecordedDefault,
		in.VIN, in.ModelCode, in.EngineCode, in.ColorCode, in.ColorName, in.CatalogURL)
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
	// Fehlt ein Feld (z. B. älterer Client), bleibt der gespeicherte Wert.
	cur, err := s.Get(ctx, userID, carID)
	if err != nil {
		return Car{}, err
	}
	if in.UnrecordedDefault == "" {
		in.UnrecordedDefault = cur.UnrecordedDefault
	}
	for _, f := range []struct{ in, cur **string }{{&in.VIN, &cur.VIN}, {&in.ModelCode, &cur.ModelCode},
		{&in.EngineCode, &cur.EngineCode}, {&in.ColorCode, &cur.ColorCode}, {&in.ColorName, &cur.ColorName},
		{&in.CatalogURL, &cur.CatalogURL}} {
		if *f.in == nil {
			*f.in = *f.cur
		}
	}
	if err := in.Normalize(); err != nil {
		return Car{}, err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE cars SET manufacturer = ?, model = ?, year = ?, power_ps = ?,
		power_unit = ?, fuel = ?, transmission = ?, engine_ccm = ?, mileage_km = ?, odo_unit = ?,
		plate = ?, notes = ?, tax_cents = ?, insurance_cents = ?, purchase_date = ?,
		purchase_price_cents = ?, unrecorded_default = ?, model_code = ?, engine_code = ?, color_code = ?,
		color_name = ?, catalog_url = ?,
		-- Die Antwort der NHTSA gehört zur alten FIN (rechts steht der alte Wert).
		vin_data = CASE WHEN vin = ? THEN vin_data END,
		vin_fetched_at = CASE WHEN vin = ? THEN vin_fetched_at END,
		vin = ? WHERE id = ?`,
		in.Manufacturer, in.Model, in.Year, in.PowerPS, in.PowerUnit, in.Fuel, in.Transmission,
		in.EngineCCM, in.MileageKm, in.OdoUnit, in.Plate, in.Notes, in.TaxCents, in.InsuranceCents,
		in.PurchaseDate, in.PurchasePriceCents, in.UnrecordedDefault,
		in.ModelCode, in.EngineCode, in.ColorCode, in.ColorName, in.CatalogURL, in.VIN, in.VIN, in.VIN, carID)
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
	files, err := deleteCar(ctx, tx, carID)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.Files.Remove(files...)
	return nil
}

// deleteCar löscht ein Fahrzeug in tx. Die Datensätze verschwinden per Kaskade;
// die zurückgegebenen Dateien darf erst löschen, wer die Transaktion bestätigt hat.
func deleteCar(ctx context.Context, tx *sql.Tx, carID int64) ([]string, error) {
	files, err := attachmentFiles(ctx, tx, carID)
	if err != nil {
		return nil, err
	}
	// new_id 0 = "in v2 gelöscht": Ein erneuter v1-Import legt das Fahrzeug nicht
	// wieder an und hängt nichts an ein Fahrzeug, das diese ID später bekommt.
	if _, err := tx.ExecContext(ctx, `UPDATE import_map SET new_id = 0 WHERE kind = 'car' AND new_id = ?`, carID); err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM cars WHERE id = ?`, carID)
	return files, err
}

// DeleteOwnedBy löscht in tx alle Fahrzeuge eines Benutzers und beendet die
// Freigaben an ihn (Kontolöschung). cleanup entfernt die Bild- und Belegdateien
// und darf erst nach dem Commit laufen.
func (s *Store) DeleteOwnedBy(ctx context.Context, tx *sql.Tx, userID int64) (cleanup func(), err error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM cars WHERE owner_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	var files []string
	for _, id := range ids {
		f, err := deleteCar(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		files = append(files, f...)
	}
	// Vor dem Löschen des Kontos: sonst rissen dessen Wartungsarten Lücken in
	// die Einträge fremder Fahrzeuge.
	if err := leaveAll(ctx, tx, userID); err != nil {
		return nil, err
	}
	return func() { s.Files.Remove(files...) }, nil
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
