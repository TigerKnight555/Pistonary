package importv1

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/dates"
)

type v1Maintenance struct {
	id, carID, typeID                       sql.NullInt64
	key, name, description, location, notes sql.NullString
	date                                    any
	mileage, cost                           sql.NullFloat64
}

type v1MaintType struct {
	id         int64
	name       string
	months, km sql.NullFloat64
	standard   sql.NullBool
}

func (t v1MaintType) custom() bool { return t.standard.Valid && !t.standard.Bool }

type v1Interval struct {
	carID, typeID sql.NullInt64
	months, km    sql.NullFloat64
	active        sql.NullBool
}

type v1Maint struct {
	entries   []v1Maintenance
	types     []v1MaintType
	intervals []v1Interval
	// individual: v1-Fahrzeuge mit eingeschalteten eigenen Intervallen.
	individual map[int64]bool
}

// readTable liest alle Zeilen; fehlt die Tabelle, gibt es nichts zu importieren.
func readTable(ctx context.Context, src *sql.DB, table, query string, scan func(*sql.Rows) error) error {
	var n int
	if err := src.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil || n == 0 {
		return err
	}
	rows, err := src.QueryContext(ctx, query)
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

func readMaintenance(ctx context.Context, src *sql.DB) (v1Maint, error) {
	var m v1Maint
	err := readTable(ctx, src, "maintenance", `SELECT id, carId, lastMileage, maintenanceTypeId, type, name,
		description, location, notes, lastPerformed, cost FROM maintenance ORDER BY id`, func(r *sql.Rows) error {
		var e v1Maintenance
		err := r.Scan(&e.id, &e.carID, &e.mileage, &e.typeID, &e.key, &e.name, &e.description, &e.location,
			&e.notes, &e.date, &e.cost)
		m.entries = append(m.entries, e)
		return err
	})
	if err != nil {
		return m, err
	}
	err = readTable(ctx, src, "maintenance_types", `SELECT id, name, default_time_interval, default_mileage_interval,
		is_standard FROM maintenance_types ORDER BY id`, func(r *sql.Rows) error {
		var t v1MaintType
		var name sql.NullString
		err := r.Scan(&t.id, &name, &t.months, &t.km, &t.standard)
		t.name = strings.TrimSpace(name.String)
		m.types = append(m.types, t)
		return err
	})
	if err != nil {
		return m, err
	}
	err = readTable(ctx, src, "car_maintenance_intervals", `SELECT car_id, maintenance_type_id, time_interval,
		mileage_interval, is_active FROM car_maintenance_intervals ORDER BY id`, func(r *sql.Rows) error {
		var i v1Interval
		err := r.Scan(&i.carID, &i.typeID, &i.months, &i.km, &i.active)
		m.intervals = append(m.intervals, i)
		return err
	})
	if err != nil {
		return m, err
	}
	m.individual, err = readIndividualFlags(ctx, src)
	return m, err
}

// readIndividualFlags liest car.useIndividualIntervals; fehlt die Spalte, gilt
// die Einstellung überall als aus.
func readIndividualFlags(ctx context.Context, src *sql.DB) (map[int64]bool, error) {
	flags := map[int64]bool{}
	var n int
	if err := src.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('car')
		WHERE name = 'useIndividualIntervals'`).Scan(&n); err != nil || n == 0 {
		return flags, err
	}
	err := readTable(ctx, src, "car", `SELECT id FROM car WHERE useIndividualIntervals = 1`, func(r *sql.Rows) error {
		var id int64
		err := r.Scan(&id)
		flags[id] = true
		return err
	})
	return flags, err
}

// positive liefert nil für fehlende oder nicht positive Werte.
func positive(n sql.NullFloat64) any {
	if !n.Valid || math.Round(n.Float64) <= 0 {
		return nil
	}
	return int64(math.Round(n.Float64))
}

// baseName entfernt einen Klammerzusatz: "Zündkerzen (Benziner)" → "zündkerzen".
func baseName(s string) string {
	s, _, _ = strings.Cut(strings.ToLower(s), "(")
	return strings.TrimSpace(s)
}

type maintImporter struct {
	tx      *sql.Tx
	std     map[string]int64 // Schlüssel → v2-ID
	labels  map[int64]string // v2-ID → Bezeichnung der Standardart
	v1Types map[int64]v1MaintType
}

// standardByName ordnet einen v1-Namen einer Standardart zu (0 = keine).
func (m *maintImporter) standardByName(name string) int64 {
	for id, label := range m.labels {
		if strings.EqualFold(label, strings.TrimSpace(name)) {
			return id
		}
	}
	for id, label := range m.labels {
		if baseName(label) == baseName(name) {
			return id
		}
	}
	return 0
}

// customType liefert die v2-Art zu einer eigenen v1-Art für einen Besitzer und
// legt sie bei Bedarf an. 0 = wurde in v2 gelöscht und bleibt gelöscht.
func (m *maintImporter) customType(ctx context.Context, owner int64, t v1MaintType) (int64, error) {
	if t.name == "" {
		return 0, nil
	}
	kind := fmt.Sprintf("maint_type:%d", owner)
	id, ok, err := mapped(ctx, m.tx, kind, t.id)
	if err != nil {
		return 0, err
	}
	if ok {
		var found int64
		err := m.tx.QueryRowContext(ctx, `SELECT id FROM maintenance_types
			WHERE id = ? AND (user_id IS NULL OR user_id = ?)`, id, owner).Scan(&found)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return found, err
	}
	for stdID, label := range m.labels {
		if strings.EqualFold(label, t.name) {
			return stdID, remember(ctx, m.tx, kind, t.id, stdID)
		}
	}
	if id, err = m.ownType(ctx, owner, t.name); err != nil {
		return 0, err
	}
	if id == 0 {
		res, err := m.tx.ExecContext(ctx, `INSERT INTO maintenance_types(key, label, grp, interval_km, interval_months,
			sort_order, user_id) VALUES('', ?, 'Eigene Wartungen', ?, ?, 1000, ?)`, t.name, positive(t.km), positive(t.months), owner)
		if err != nil {
			return 0, fmt.Errorf("Wartungsart %q anlegen: %w", t.name, err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, err
		}
		if _, err := m.tx.ExecContext(ctx, `UPDATE maintenance_types SET key = ? WHERE id = ?`, fmt.Sprintf("custom_%d", id), id); err != nil {
			return 0, err
		}
	}
	return id, remember(ctx, m.tx, kind, t.id, id)
}

// ownType sucht eine eigene Art des Besitzers ohne Rücksicht auf Groß- und
// Kleinschreibung (auch Umlaute, das kann SQLite nicht). 0 = keine.
func (m *maintImporter) ownType(ctx context.Context, owner int64, name string) (int64, error) {
	rows, err := m.tx.QueryContext(ctx, `SELECT id, label FROM maintenance_types WHERE user_id = ? ORDER BY id`, owner)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var label string
		if err := rows.Scan(&id, &label); err != nil {
			return 0, err
		}
		if strings.EqualFold(label, name) {
			return id, nil
		}
	}
	return 0, rows.Err()
}

func (m *maintImporter) owner(ctx context.Context, car int64) (int64, error) {
	var owner int64
	err := m.tx.QueryRowContext(ctx, `SELECT owner_id FROM cars WHERE id = ?`, car).Scan(&owner)
	return owner, err
}

// entryType bestimmt die v2-Art eines v1-Eintrags; 0 = unbekannt.
func (m *maintImporter) entryType(ctx context.Context, car int64, e v1Maintenance) (int64, error) {
	key := strings.TrimSpace(e.key.String)
	if key == "engine_oil" || key == "oil_filter" {
		key = "oil_change"
	}
	custom, isCustom := m.v1Types[e.typeID.Int64]
	isCustom = e.typeID.Valid && isCustom && custom.custom()
	if !isCustom {
		if id, ok := m.std[key]; ok {
			return id, nil
		}
		for _, t := range m.v1Types {
			if t.custom() && strings.EqualFold(t.name, key) {
				custom, isCustom = t, true
				break
			}
		}
	}
	if !isCustom {
		return 0, nil
	}
	owner, err := m.owner(ctx, car)
	if err != nil {
		return 0, err
	}
	return m.customType(ctx, owner, custom)
}

func tireSeason(name string) any {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "winterreifen"):
		return "winter"
	case strings.Contains(n, "sommerreifen"):
		return "summer"
	case strings.Contains(n, "allwetterreifen"):
		return "allseason"
	}
	return nil
}

func importMaintenance(ctx context.Context, tx *sql.Tx, carRows []v1Car, data v1Maint, rep *Report) error {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return fmt.Errorf("Zeitzone Europe/Berlin: %w", err)
	}
	m := &maintImporter{tx: tx, std: map[string]int64{}, labels: map[int64]string{}, v1Types: map[int64]v1MaintType{}}
	for _, t := range data.types {
		m.v1Types[t.id] = t
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, key, label FROM maintenance_types WHERE user_id IS NULL`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var key, label string
		if err := rows.Scan(&id, &key, &label); err != nil {
			return err
		}
		m.std[key], m.labels[id] = id, label
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	gate := newCarGate(carRows)
	if err := m.visits(ctx, gate, data.entries, loc, rep); err != nil {
		return err
	}
	gate.warn(rep, "Wartung(en)")
	return m.settings(ctx, newCarGate(carRows), data, rep)
}

// visits übernimmt je v1-Wartung einen Termin mit einer Position. Fälligkeiten
// und Intervall-Kopien aus v1 werden nicht übernommen.
func (m *maintImporter) visits(ctx context.Context, gate *carGate, entries []v1Maintenance, loc *time.Location, rep *Report) error {
	for _, e := range entries {
		car, carOK, skip, err := gate.check(ctx, m.tx, e.carID)
		if err != nil {
			return err
		}
		if skip {
			rep.VisitsSkipped++
			continue
		}
		// Schon übernommen: auch dann nicht neu anlegen, wenn in v2 gelöscht.
		if _, ok, err := mapped(ctx, m.tx, "maintenance", e.id.Int64); err != nil {
			return err
		} else if ok {
			rep.VisitsSkipped++
			continue
		}
		if !carOK {
			rep.warnf("Wartung %d übersprungen: Fahrzeug (v1-Fahrzeug %d) wurde nicht übernommen.", e.id.Int64, e.carID.Int64)
			rep.VisitsSkipped++
			continue
		}
		date, ok := berlinDate(e.date, loc)
		if !ok {
			rep.warnf("Wartung %d übersprungen: Datum %v nicht lesbar.", e.id.Int64, e.date)
			rep.VisitsSkipped++
			continue
		}
		if !dates.InRange(date, dates.NextYear) {
			rep.warnf("Wartung %d übersprungen: Datum %s liegt außerhalb des gültigen Bereichs.", e.id.Int64, date)
			rep.VisitsSkipped++
			continue
		}
		typeID, err := m.entryType(ctx, car, e)
		if err != nil {
			return err
		}
		name := strings.TrimSpace(e.name.String)
		if typeID == 0 {
			typeID = m.std["other"]
			rep.warnf("Wartung %d: unbekannte Art %q, als „Sonstiges“ übernommen.", e.id.Int64, e.key.String)
		}
		title := ""
		if typeID == m.std["other"] {
			if title = name; title == "" {
				title = "Sonstiges"
			}
		}
		var season any
		if typeID == m.std["tire_change"] {
			season = tireSeason(name)
		}
		var mileage any
		if e.mileage.Valid && e.mileage.Float64 > 0 {
			mileage = e.mileage.Float64
		}
		var cost any
		switch {
		case e.cost.Valid && e.cost.Float64 < 0:
			rep.warnf("Wartung %d: negative Kosten nicht übernommen.", e.id.Int64)
		case e.cost.Valid:
			cost = int64(math.Round(e.cost.Float64 * 100))
		}
		performedBy, shop := "self", strings.TrimSpace(e.location.String)
		if shop == "" || strings.EqualFold(shop, "Selbst gemacht") {
			shop = ""
		} else {
			performedBy = "shop"
		}
		notes := strings.TrimSpace(e.description.String)
		if n := strings.TrimSpace(e.notes.String); n != "" && n != notes {
			notes = strings.TrimSpace(notes + "\n" + n)
		}
		res, err := m.tx.ExecContext(ctx, `INSERT INTO visits(car_id, date, mileage_km, performed_by, shop, notes)
			VALUES(?, ?, ?, ?, ?, ?)`, car, date, mileage, performedBy, shop, notes)
		if err != nil {
			return fmt.Errorf("Wartung %d anlegen: %w", e.id.Int64, err)
		}
		visitID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := m.tx.ExecContext(ctx, `INSERT INTO visit_items(visit_id, type_id, title, cost_cents, tire_season)
			VALUES(?, ?, ?, ?, ?)`, visitID, typeID, title, cost, season); err != nil {
			return fmt.Errorf("Wartung %d anlegen: %w", e.id.Int64, err)
		}
		if err := remember(ctx, m.tx, "maintenance", e.id.Int64, visitID); err != nil {
			return err
		}
		rep.VisitsImported++
	}
	return nil
}

// settings übernimmt die v1-Intervalle je Fahrzeug mit eigenen Intervallen,
// sofern v2 noch keine Einstellung für diese Art hat.
func (m *maintImporter) settings(ctx context.Context, gate *carGate, data v1Maint, rep *Report) error {
	warned := map[int64]bool{} // je v1-Fahrzeug nur eine Warnung
	warnOnce := func(car int64, format string) {
		if !warned[car] {
			warned[car] = true
			rep.warnf(format, car)
		}
	}
	for _, i := range data.intervals {
		car, carOK, skip, err := gate.check(ctx, m.tx, i.carID)
		if err != nil {
			return err
		}
		t, known := m.v1Types[i.typeID.Int64]
		if !carOK {
			if !skip { // sonst meldet gate.warn das Fahrzeug
				warnOnce(i.carID.Int64, "Intervalle von v1-Fahrzeug %d nicht übernommen: Fahrzeug wurde nicht übernommen.")
			}
			continue
		}
		if !data.individual[i.carID.Int64] {
			warnOnce(i.carID.Int64, "Intervalle von v1-Fahrzeug %d nicht übernommen: individuelle Intervalle waren in v1 ausgeschaltet.")
			continue
		}
		var typeID int64
		switch {
		case known && t.custom():
			owner, err := m.owner(ctx, car)
			if err != nil {
				return err
			}
			if typeID, err = m.customType(ctx, owner, t); err != nil {
				return err
			}
			if typeID == 0 {
				continue
			}
		case known:
			typeID = m.standardByName(t.name)
		}
		if typeID == 0 {
			rep.warnf("Intervall von v1-Fahrzeug %d nicht übernommen: Wartungsart %d %q unbekannt.", i.carID.Int64, i.typeID.Int64, t.name)
			continue
		}
		// Eigenes Intervall nur, wenn es vom v1-Standard der Art abweicht.
		km, months := positive(i.km), positive(i.months)
		custom := (km != nil || months != nil) && (km != positive(t.km) || months != positive(t.months))
		if !custom {
			km, months = nil, nil
		}
		if _, err := m.tx.ExecContext(ctx, `INSERT INTO car_maintenance_settings(car_id, type_id, interval_custom,
			interval_km, interval_months, active) VALUES(?, ?, ?, ?, ?, ?) ON CONFLICT(car_id, type_id) DO NOTHING`,
			car, typeID, custom, km, months, !i.active.Valid || i.active.Bool); err != nil {
			return err
		}
	}
	gate.warn(rep, "Intervall(e)")
	return nil
}
