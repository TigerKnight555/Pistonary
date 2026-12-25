package maint

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/undo"
)

// Store liest und schreibt Wartungsdaten. Fahrzeugzugriffe werden geprüft, bevor
// eine Transaktion geöffnet wird; alle Zeilen werden vollständig gelesen, bevor
// die nächste Abfrage beginnt (es gibt nur eine DB-Verbindung).
type Store struct {
	db   *sql.DB
	cars *cars.Store
}

func NewStore(db *sql.DB, c *cars.Store) *Store { return &Store{db: db, cars: c} }

// query liest alle Zeilen einer Abfrage.
func query(ctx context.Context, db *sql.DB, scan func(*sql.Rows) error, q string, args ...any) error {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

const typeColumns = `id, key, label, grp, interval_km, interval_months, user_id IS NOT NULL, ifnull(user_id = ?2, 0)
	FROM maintenance_types `

const typeOrder = ` ORDER BY user_id IS NOT NULL, sort_order, id`

func (s *Store) types(ctx context.Context, q string, args ...any) ([]Type, error) {
	out := []Type{}
	err := query(ctx, s.db, func(r *sql.Rows) error {
		var t Type
		err := r.Scan(&t.ID, &t.Key, &t.Label, &t.Group, &t.IntervalKm, &t.IntervalMonths, &t.Custom, &t.Own)
		out = append(out, t)
		return err
	}, q, args...)
	return out, err
}

// Types liefert die Standardarten und die eigenen Arten des Benutzers.
func (s *Store) Types(ctx context.Context, userID int64) ([]Type, error) {
	// ?1 bleibt frei, damit typeColumns für beide Abfragen gilt.
	return s.types(ctx, `SELECT `+typeColumns+`WHERE ?1 IS NULL AND (user_id IS NULL OR user_id = ?2)`+typeOrder, nil, userID)
}

// CarTypes liefert die an einem Fahrzeug sichtbaren und wählbaren Arten
// (Regeln in internal/cars/types.go).
func (s *Store) CarTypes(ctx context.Context, userID, carID int64) ([]Type, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return nil, err
	}
	return s.types(ctx, `SELECT `+typeColumns+`WHERE user_id IS NULL OR user_id = ?2 OR id IN (`+cars.UsedTypes+`)`+typeOrder,
		carID, userID)
}

func (s *Store) typeMap(ctx context.Context, userID, carID int64) (map[int64]Type, error) {
	list, err := s.CarTypes(ctx, userID, carID)
	m := make(map[int64]Type, len(list))
	for _, t := range list {
		m[t.ID] = t
	}
	return m, err
}

func checkLabel(types []Type, label string, ownID int64) error {
	if slices.ContainsFunc(types, func(t Type) bool { return t.ID != ownID && strings.EqualFold(t.Label, label) }) {
		return apperr.Invalid("Eine Wartungsart mit diesem Namen gibt es schon.")
	}
	return nil
}

func (s *Store) CreateType(ctx context.Context, userID int64, in TypeInput) (Type, error) {
	if err := in.Normalize(); err != nil {
		return Type{}, err
	}
	types, err := s.Types(ctx, userID)
	if err != nil {
		return Type{}, err
	}
	if err := checkLabel(types, in.Label, 0); err != nil {
		return Type{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Type{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO maintenance_types(key, label, grp, interval_km, interval_months, sort_order, user_id)
		VALUES('', ?, ?, ?, ?, 1000, ?)`, in.Label, CustomGroup, in.IntervalKm, in.IntervalMonths, userID)
	if err != nil {
		return Type{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Type{}, err
	}
	key := fmt.Sprintf("custom_%d", id)
	if _, err := tx.ExecContext(ctx, `UPDATE maintenance_types SET key = ? WHERE id = ?`, key, id); err != nil {
		return Type{}, err
	}
	return Type{ID: id, Key: key, Label: in.Label, Group: CustomGroup, IntervalKm: in.IntervalKm,
		IntervalMonths: in.IntervalMonths, Custom: true, Own: true}, tx.Commit()
}

// ownType liefert eine eigene Art; Standard- und fremde Arten gelten als nicht vorhanden.
func (s *Store) ownType(ctx context.Context, userID, id int64) (Type, []Type, error) {
	types, err := s.Types(ctx, userID)
	if err != nil {
		return Type{}, nil, err
	}
	i := slices.IndexFunc(types, func(t Type) bool { return t.ID == id && t.Custom })
	if i < 0 {
		return Type{}, nil, apperr.ErrNotFound
	}
	return types[i], types, nil
}

func (s *Store) UpdateType(ctx context.Context, userID, id int64, in TypeInput) (Type, error) {
	t, types, err := s.ownType(ctx, userID, id)
	if err != nil {
		return Type{}, err
	}
	if err := in.Normalize(); err != nil {
		return Type{}, err
	}
	if err := checkLabel(types, in.Label, id); err != nil {
		return Type{}, err
	}
	t.Label, t.IntervalKm, t.IntervalMonths = in.Label, in.IntervalKm, in.IntervalMonths
	_, err = s.db.ExecContext(ctx, `UPDATE maintenance_types SET label = ?, interval_km = ?, interval_months = ? WHERE id = ?`,
		t.Label, t.IntervalKm, t.IntervalMonths, id)
	return t, err
}

func (s *Store) DeleteType(ctx context.Context, userID, id int64) error {
	if _, _, err := s.ownType(ctx, userID, id); err != nil {
		return err
	}
	var used int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM visit_items WHERE type_id = ?`, id).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return apperr.Conflict("Diese Wartungsart wird in Einträgen verwendet und kann nicht gelöscht werden.")
	}
	// Nichts stillschweigend ändern, was andere sehen: Verweise an fremden
	// Fahrzeugen und Einträge an eigenen geteilten.
	const refs = `SELECT car_id FROM todos WHERE type_id = ?1
		UNION SELECT car_id FROM catalog_parts WHERE type_id = ?1
		UNION SELECT car_id FROM shopping_items WHERE type_id = ?1`
	var shared bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM cars c WHERE
		c.owner_id <> ?2 AND c.id IN (`+refs+` UNION SELECT car_id FROM car_maintenance_settings WHERE type_id = ?1 AND tracked = 1)
		OR c.id IN (`+refs+`) AND EXISTS(SELECT 1 FROM car_shares WHERE car_id = c.id))`, id, userID).Scan(&shared); err != nil {
		return err
	}
	if shared {
		return apperr.Conflict("Diese Wartungsart wird bei einem geteilten Fahrzeug verwendet. Bitte dort zuerst die Zuordnung bzw. Überwachung entfernen.")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// new_id 0 = "in v2 gelöscht", damit ein v1-Re-Import die Art nicht mit einer
	// später neu vergebenen ID verwechselt oder wieder anlegt.
	if _, err := tx.ExecContext(ctx, `UPDATE import_map SET new_id = 0 WHERE kind LIKE 'maint_type:%' AND new_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM maintenance_types WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveSetting ersetzt die Einstellung einer Art für ein Fahrzeug.
func (s *Store) SaveSetting(ctx context.Context, userID, carID, typeID int64, in SettingInput) error {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return err
	}
	if err := in.Normalize(); err != nil {
		return err
	}
	return s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		if ok, err := cars.Selectable(ctx, tx, userID, carID, typeID); err != nil || !ok {
			return errors.Join(apperr.ErrNotFound, err)
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO car_maintenance_settings(car_id, type_id, tracked, interval_custom,
			interval_km, interval_months, active, unrecorded) VALUES(?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(car_id, type_id) DO UPDATE SET tracked = excluded.tracked, interval_custom = excluded.interval_custom,
			interval_km = excluded.interval_km, interval_months = excluded.interval_months, active = excluded.active,
			unrecorded = excluded.unrecorded`,
			carID, typeID, in.Tracked, in.IntervalCustom, in.IntervalKm, in.IntervalMonths, in.Active == nil || *in.Active, in.Unrecorded)
		return err
	})
}

// SetTracked setzt die gesamte Auswahl überwachter Arten eines Fahrzeugs.
func (s *Store) SetTracked(ctx context.Context, userID, carID int64, typeIDs []int64) error {
	types, err := s.typeMap(ctx, userID, carID)
	if err != nil {
		return err
	}
	return s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		selected := map[int64]bool{}
		for _, id := range typeIDs {
			if ok, err := cars.Selectable(ctx, tx, userID, carID, id); err != nil || !ok {
				return errors.Join(apperr.ErrNotFound, err)
			}
			selected[id] = true
		}
		// Arten, die inzwischen nicht mehr wählbar sind, bleiben unberührt.
		for id, t := range types {
			if ok, err := cars.Selectable(ctx, tx, userID, carID, id); err != nil {
				return err
			} else if !ok {
				continue
			}
			// Nicht gewählte eigene Arten bekommen nur dann eine neue Zeile, wenn das
			// Fahrzeug Einträge dazu hat: Die zählen sonst als Auswahl. Ohne Einträge
			// sind sie ohnehin nicht überwacht, und private Arten stünden am Fahrzeug.
			q := `INSERT INTO car_maintenance_settings(car_id, type_id, tracked) VALUES(?, ?, ?)
				ON CONFLICT(car_id, type_id) DO UPDATE SET tracked = excluded.tracked`
			args := []any{carID, id, selected[id]}
			if t.Custom && !selected[id] {
				q = `INSERT INTO car_maintenance_settings(car_id, type_id, tracked)
					SELECT ?1, ?2, 0 WHERE EXISTS(SELECT 1 FROM car_maintenance_settings WHERE car_id = ?1 AND type_id = ?2)
						OR EXISTS(SELECT 1 FROM visit_items i JOIN visits v ON v.id = i.visit_id WHERE v.car_id = ?1 AND i.type_id = ?2)
					ON CONFLICT(car_id, type_id) DO UPDATE SET tracked = excluded.tracked`
				args = args[:2]
			}
			if _, err := tx.ExecContext(ctx, q, args...); err != nil {
				return err
			}
		}
		return nil
	})
}

const visitColumns = `v.id, v.car_id, v.date, v.mileage_km, v.performed_by, v.shop, v.labor_cents, v.invoice, v.notes`

// loadVisits liefert Termine samt Positionen und Teilen, neueste zuerst.
// where bezieht sich auf die Tabelle visits (Alias v).
func (s *Store) loadVisits(ctx context.Context, where string, arg int64) ([]Visit, error) {
	out := []Visit{}
	err := query(ctx, s.db, func(r *sql.Rows) error {
		v := Visit{Items: []Item{}, Parts: []Part{}, Attachments: []cars.Attachment{}}
		err := r.Scan(&v.ID, &v.CarID, &v.Date, &v.MileageKm, &v.PerformedBy, &v.Shop, &v.LaborCents, &v.Invoice, &v.Notes)
		out = append(out, v)
		return err
	}, `SELECT `+visitColumns+` FROM visits v WHERE `+where+` ORDER BY v.date DESC, v.mileage_km DESC, v.id DESC`, arg)
	if err != nil {
		return nil, err
	}
	index := make(map[int64]*Visit, len(out))
	for i := range out {
		index[out[i].ID] = &out[i]
	}
	err = query(ctx, s.db, func(r *sql.Rows) error {
		var visitID int64
		var it Item
		err := r.Scan(&visitID, &it.ID, &it.TypeID, &it.TypeKey, &it.Label, &it.Title, &it.CostCents, &it.TireSeason,
			&it.TireSetID.ID, &it.OilSpec, &it.OilLiters, &it.OilNorm, &it.DueDate, &it.DueKm, &it.Notes)
		if v := index[visitID]; v != nil {
			v.Items = append(v.Items, it)
		}
		return err
	}, `SELECT i.visit_id, i.id, i.type_id, t.key, t.label, i.title, i.cost_cents, i.tire_season, i.tire_set_id,
		i.oil_spec, i.oil_liters, i.oil_norm, i.due_date, i.due_km, i.notes
		FROM visit_items i JOIN visits v ON v.id = i.visit_id JOIN maintenance_types t ON t.id = i.type_id
		WHERE `+where+` ORDER BY i.id`, arg)
	if err != nil {
		return nil, err
	}
	err = query(ctx, s.db, func(r *sql.Rows) error {
		var visitID int64
		var p Part
		err := r.Scan(&visitID, &p.Name, &p.PartNo, &p.PriceCents)
		if v := index[visitID]; v != nil {
			v.Parts = append(v.Parts, p)
		}
		return err
	}, `SELECT p.visit_id, p.name, p.part_no, p.price_cents FROM visit_parts p JOIN visits v ON v.id = p.visit_id
		WHERE `+where+` ORDER BY p.id`, arg)
	if err != nil {
		return nil, err
	}
	err = query(ctx, s.db, func(r *sql.Rows) error {
		var visitID int64
		var a cars.Attachment
		err := r.Scan(&visitID, &a.ID, &a.Kind, &a.Version)
		if v := index[visitID]; v != nil {
			v.Attachments = append(v.Attachments, a)
		}
		return err
	}, `SELECT a.visit_id, a.id, a.kind, substr(a.file_name, 1, 16) FROM attachments a JOIN visits v ON v.id = a.visit_id
		WHERE `+where+` ORDER BY a.id`, arg)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].sum()
	}
	return out, nil
}

// Visits liefert alle Termine eines Fahrzeugs, neueste zuerst.
func (s *Store) Visits(ctx context.Context, userID, carID int64) ([]Visit, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return nil, err
	}
	return s.loadVisits(ctx, `v.car_id = ?`, carID)
}

// Visit liefert einen Termin, sofern der Benutzer Zugriff auf das Fahrzeug hat.
func (s *Store) Visit(ctx context.Context, userID, id int64) (Visit, error) {
	var carID int64
	err := s.db.QueryRowContext(ctx, `SELECT car_id FROM visits WHERE id = ?`, id).Scan(&carID)
	if errors.Is(err, sql.ErrNoRows) {
		return Visit{}, apperr.ErrNotFound
	}
	if err != nil {
		return Visit{}, err
	}
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return Visit{}, err
	}
	list, err := s.loadVisits(ctx, `v.id = ?`, id)
	if err != nil {
		return Visit{}, err
	}
	if len(list) == 0 {
		return Visit{}, apperr.ErrNotFound
	}
	return list[0], nil
}

func (s *Store) CreateVisit(ctx context.Context, userID, carID int64, in VisitInput) (Visit, error) {
	return s.saveVisit(ctx, userID, carID, 0, nil, in)
}

func (s *Store) UpdateVisit(ctx context.Context, userID, id int64, in VisitInput) (Visit, error) {
	old, err := s.Visit(ctx, userID, id)
	if err != nil {
		return Visit{}, err
	}
	return s.saveVisit(ctx, userID, old.CarID, id, old.Parts, in)
}

// saveVisit legt einen Termin an (id 0) oder ersetzt ihn samt Positionen und
// Teilen; had sind die bisherigen Teile.
func (s *Store) saveVisit(ctx context.Context, userID, carID, id int64, had []Part, in VisitInput) (Visit, error) {
	types, err := s.typeMap(ctx, userID, carID)
	if err != nil {
		return Visit{}, err
	}
	if err := in.normalize(types); err != nil {
		return Visit{}, err
	}
	if err := cars.CheckKey(in.Key); err != nil {
		return Visit{}, err
	}
	created := id == 0
	if err := s.resolveTireSets(ctx, carID, id, types, in.Items); err != nil {
		return Visit{}, err
	}
	err = s.cars.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		// Wiederholung eines Anlegens: den vorhandenen Termin liefern. Gesucht wird
		// nur an diesem (schon geprüften) Fahrzeug.
		if id == 0 && in.Key != "" {
			var existing int64
			err := tx.QueryRowContext(ctx, `SELECT id FROM visits WHERE car_id = ? AND idem_key = ?`, carID, in.Key).Scan(&existing)
			if err == nil {
				id = existing // gelesen wird nach der Transaktion
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		// Vor jeder Änderung: Die Freigabe eines Erstellers kann geendet haben.
		for _, it := range in.Items {
			if ok, err := cars.Selectable(ctx, tx, userID, carID, it.TypeID); err != nil {
				return err
			} else if !ok {
				return apperr.Invalid("Unbekannte Wartungsart.")
			}
		}
		// Erledigte Vormerkung bzw. verschobener Eintrag und Termin in derselben Transaktion.
		for _, r := range []struct {
			id    *int64
			query string
		}{
			{in.TodoID, `DELETE FROM todos WHERE id = ? AND car_id = ?`},
			{in.EventID, `DELETE FROM events WHERE id = ? AND car_id = ?`},
		} {
			if id != 0 || r.id == nil {
				continue
			}
			res, err := tx.ExecContext(ctx, r.query, *r.id, carID)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil {
				return err
			} else if n == 0 {
				return apperr.ErrNotFound
			}
		}
		// Eine abgewählte Art erscheint wieder, sobald sie neu erfasst wird.
		for _, it := range in.Items {
			if _, err := tx.ExecContext(ctx, `UPDATE car_maintenance_settings SET tracked = 1
				WHERE car_id = ?1 AND type_id = ?2 AND tracked = 0
				AND type_id NOT IN (SELECT id FROM maintenance_types WHERE user_id IS NULL AND key = '`+KeyOther+`')
				AND NOT EXISTS(SELECT 1 FROM visit_items WHERE visit_id = ?3 AND type_id = ?2)`, carID, it.TypeID, id); err != nil {
				return err
			}
		}
		args := []any{in.Date, in.MileageKm, in.PerformedBy, in.Shop, in.LaborCents, in.Invoice, in.Notes}
		if id == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO visits(date, mileage_km, performed_by, shop, labor_cents, invoice,
			notes, car_id, idem_key) VALUES(?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''))`, append(args, carID, in.Key)...)
			if err != nil {
				return err
			}
			if id, err = res.LastInsertId(); err != nil {
				return err
			}
		} else {
			for _, q := range []string{`DELETE FROM visit_items WHERE visit_id = ?`, `DELETE FROM visit_parts WHERE visit_id = ?`} {
				if _, err := tx.ExecContext(ctx, q, id); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE visits SET date = ?, mileage_km = ?, performed_by = ?, shop = ?,
			labor_cents = ?, invoice = ?, notes = ? WHERE id = ?`, append(args, id)...); err != nil {
				return err
			}
		}
		for _, it := range in.Items {
			if _, err := tx.ExecContext(ctx, `INSERT INTO visit_items(visit_id, type_id, title, cost_cents, tire_season,
			tire_set_id, oil_spec, oil_liters, oil_norm, due_date, due_km, notes)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				id, it.TypeID, it.Title, it.CostCents, it.TireSeason, it.TireSetID.ID, it.OilSpec, it.OilLiters, it.OilNorm, it.DueDate,
				it.DueKm, it.Notes); err != nil {
				return err
			}
		}
		for _, p := range in.Parts {
			if _, err := tx.ExecContext(ctx, `INSERT INTO visit_parts(visit_id, name, part_no, price_cents) VALUES(?, ?, ?, ?)`,
				id, p.Name, p.PartNo, p.PriceCents); err != nil {
				return err
			}
		}
		added := addedParts(had, in.Parts)
		if created && backdated(in.Date, time.Now()) {
			added = nil
		}
		return tickShopping(ctx, tx, carID, added)
	})
	if err != nil {
		return Visit{}, err
	}
	return s.Visit(ctx, userID, id)
}

// DeleteVisit löscht den Termin samt Belegen; die Dateien erst nach dem Commit.
func (s *Store) DeleteVisit(ctx context.Context, userID, id int64) error {
	old, err := s.Visit(ctx, userID, id)
	if err != nil {
		return err
	}
	var files []string
	if err := s.cars.Write(ctx, userID, old.CarID, func(tx *sql.Tx) error {
		if files, err = cars.DropVisitAttachments(ctx, tx, old.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM visits WHERE id = ?`, id)
		return err
	}); err != nil {
		return err
	}
	// Für "Rückgängig" bleiben die Dateien noch liegen.
	if !undo.KeepsFiles(ctx) {
		s.cars.Files.Remove(files...)
	}
	return nil
}
