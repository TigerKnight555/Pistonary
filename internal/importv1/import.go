// Package importv1 übernimmt Daten aus der SQLite-Datenbank der alten
// Pistonary-Version 1. Der Import ist inkrementell: import_map merkt sich
// alte→neue IDs, ein erneuter Lauf übernimmt nur, was neu dazugekommen ist.
// Jede Phase, die neue Tabellen anlegt, erweitert Run um ihre Daten.
package importv1

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // Europe/Berlin auch im schlanken Container

	_ "modernc.org/sqlite"

	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/dates"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

const source = "v1"

type Report struct {
	UsersCreated, UsersLinked, CarsImported, CarsSkipped int
	RefuelingsImported, RefuelingsSkipped                int
	VisitsImported, VisitsSkipped                        int // Wartungen
	ImagesImported, ImagesSkipped                        int // Fahrzeugbilder
	EventsImported, EventsSkipped                        int
	ExpensesImported, ExpensesSkipped                    int // v1: investments
	CarInfoImported                                      int // FIN/Farbe ergänzt
	Warnings                                             []string
}

func (r *Report) warnf(format string, a ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, a...))
}

// Run liest die v1-Datenbank srcPath (nur lesend) und schreibt in dst. Alles
// geschieht in einer Transaktion auf dst; bei dryRun wird sie am Ende
// zurückgerollt und es entstehen keine Dateien. Die Bilder werden vor der
// Transaktion einzeln nach files verarbeitet; ohne Commit werden sie wieder
// gelöscht. dst hat nur eine Verbindung: dst darf während der laufenden
// Transaktion nicht direkt benutzt werden.
func Run(ctx context.Context, dst *sql.DB, files uploads.Dir, srcPath string, dryRun bool) (Report, error) {
	var rep Report
	abs, err := filepath.Abs(srcPath)
	if err != nil {
		return rep, err
	}
	if _, err := os.Stat(abs); err != nil {
		return rep, fmt.Errorf("v1-Datenbank %s nicht lesbar: %w", srcPath, err)
	}
	src, err := sql.Open("sqlite", sourceDSN(abs))
	if err != nil {
		return rep, fmt.Errorf("v1-Datenbank öffnen: %w", err)
	}
	defer src.Close()
	if err := checkTables(ctx, src); err != nil {
		return rep, err
	}
	users, err := readUsers(ctx, src)
	if err != nil {
		return rep, fmt.Errorf("v1-Benutzer lesen: %w", err)
	}
	carRows, err := readCars(ctx, src)
	if err != nil {
		return rep, fmt.Errorf("v1-Fahrzeuge lesen: %w", err)
	}

	refRows, err := readRefuelings(ctx, src)
	if err != nil {
		return rep, fmt.Errorf("v1-Tankungen lesen: %w", err)
	}

	maint, err := readMaintenance(ctx, src)
	if err != nil {
		return rep, fmt.Errorf("v1-Wartungen lesen: %w", err)
	}

	logRows, err := readLogbook(ctx, src)
	if err != nil {
		return rep, fmt.Errorf("v1-Ereignisse und Ausgaben lesen: %w", err)
	}

	selected, err := readSelected(ctx, src)
	if err != nil {
		return rep, fmt.Errorf("v1-Fahrzeugauswahl lesen: %w", err)
	}

	staged, err := stageImages(ctx, dst, src, files, carRows, dryRun)
	// Räumt alles weg, was am Ende nicht in der Datenbank steht.
	defer staged.discard(files)
	if err != nil {
		return rep, fmt.Errorf("v1-Fahrzeugbilder verarbeiten: %w", err)
	}

	tx, err := dst.BeginTx(ctx, nil)
	if err != nil {
		return rep, err
	}
	defer tx.Rollback()

	if err := importUsers(ctx, tx, users, &rep); err != nil {
		return rep, err
	}
	if err := importCars(ctx, tx, carRows, &rep); err != nil {
		return rep, err
	}
	if err := importCarInfo(ctx, tx, carRows, &rep); err != nil {
		return rep, err
	}
	if err := importSelected(ctx, tx, selected); err != nil {
		return rep, err
	}
	if err := importRefuelings(ctx, tx, carRows, refRows, &rep); err != nil {
		return rep, err
	}
	if err := importMaintenance(ctx, tx, carRows, maint, &rep); err != nil {
		return rep, err
	}
	if err := importEvents(ctx, tx, carRows, logRows.events, &rep); err != nil {
		return rep, err
	}
	if err := importExpenses(ctx, tx, carRows, logRows.investments, &rep); err != nil {
		return rep, err
	}
	if err := importImages(ctx, tx, carRows, staged, &rep); err != nil {
		return rep, err
	}
	if dryRun {
		return rep, tx.Rollback()
	}
	if err := tx.Commit(); err != nil {
		return rep, err
	}
	staged.keep()
	return rep, nil
}

// sourceDSN baut eine file:-URI, die unter Windows (C:/…) und Linux funktioniert.
func sourceDSN(abs string) string {
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // Windows: C:/x → /C:/x
	}
	return (&url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro"}).String()
}

func checkTables(ctx context.Context, src *sql.DB) error {
	for _, t := range []string{"users", "car"} {
		var n int
		err := src.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, t).Scan(&n)
		if err != nil {
			return fmt.Errorf("Die Datei ist keine gültige SQLite-Datenbank: %w", err)
		}
		if n == 0 {
			return fmt.Errorf("Die Datei ist keine v1-Datenbank: Tabelle %q fehlt", t)
		}
	}
	return nil
}

type v1User struct {
	id                  int64
	email, name, passwd sql.NullString
}

func readUsers(ctx context.Context, src *sql.DB) ([]v1User, error) {
	rows, err := src.QueryContext(ctx, `SELECT id, email, name, password FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []v1User
	for rows.Next() {
		var u v1User
		if err := rows.Scan(&u.id, &u.email, &u.name, &u.passwd); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

type v1Car struct {
	id, userID                                            sql.NullInt64
	manufacturer, model, transmission, plate, fuel, notes sql.NullString
	powerUnit, mileageUnit                                sql.NullString
	imageLen                                              sql.NullInt64
	additionalInfo                                        any // JSON, beliebig kaputt
	// Zahlenspalten als float: SQLite speichert auch in INTEGER-Spalten Brüche.
	year, power, engineSize, mileage, tax, insurance sql.NullFloat64
}

func readCars(ctx context.Context, src *sql.DB) ([]v1Car, error) {
	rows, err := src.QueryContext(ctx, `SELECT id, userId, manufacturer, model, transmission, licensePlate, fuel,
		LENGTH(TRIM(image)), additionalInfo, notes, powerUnit, mileageUnit, year, power, engineSize, mileage, taxCosts, insuranceCosts
		FROM car ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []v1Car
	for rows.Next() {
		var c v1Car
		if err := rows.Scan(&c.id, &c.userID, &c.manufacturer, &c.model, &c.transmission, &c.plate, &c.fuel,
			&c.imageLen, &c.additionalInfo, &c.notes, &c.powerUnit, &c.mileageUnit, &c.year, &c.power, &c.engineSize, &c.mileage,
			&c.tax, &c.insurance); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func mapped(ctx context.Context, tx *sql.Tx, kind string, oldID int64) (newID int64, ok bool, err error) {
	err = tx.QueryRowContext(ctx,
		`SELECT new_id FROM import_map WHERE source = ? AND kind = ? AND old_id = ?`, source, kind, oldID).Scan(&newID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return newID, err == nil, err
}

func remember(ctx context.Context, tx *sql.Tx, kind string, oldID, newID int64) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO import_map(source, kind, old_id, new_id) VALUES(?, ?, ?, ?)`, source, kind, oldID, newID)
	return err
}

func importUsers(ctx context.Context, tx *sql.Tx, users []v1User, rep *Report) error {
	for _, u := range users {
		if _, ok, err := mapped(ctx, tx, "user", u.id); err != nil {
			return err
		} else if ok {
			continue
		}
		email := strings.ToLower(strings.TrimSpace(u.email.String))
		if !strings.Contains(email, "@") {
			rep.warnf("Benutzer %d übersprungen: ungültige E-Mail %q.", u.id, u.email.String)
			continue
		}
		var newID int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE email = ?`, email).Scan(&newID)
		switch {
		case err == nil:
			rep.UsersLinked++
		case errors.Is(err, sql.ErrNoRows):
			if strings.TrimSpace(u.passwd.String) == "" {
				rep.warnf("Benutzer %s übersprungen: kein Passwort-Hash vorhanden.", email)
				continue
			}
			name := strings.TrimSpace(u.name.String)
			if name == "" {
				name, _, _ = strings.Cut(email, "@")
			}
			res, err := tx.ExecContext(ctx,
				`INSERT INTO users(name, email, password_hash, is_admin)
				 VALUES(?, ?, ?, (SELECT COUNT(*) = 0 FROM users))`, name, email, u.passwd.String)
			if err != nil {
				return fmt.Errorf("Benutzer %s anlegen: %w", email, err)
			}
			if newID, err = res.LastInsertId(); err != nil {
				return err
			}
			rep.UsersCreated++
		default:
			return err
		}
		if err := remember(ctx, tx, "user", u.id, newID); err != nil {
			return err
		}
	}
	return nil
}

func importCars(ctx context.Context, tx *sql.Tx, rows []v1Car, rep *Report) error {
	for _, c := range rows {
		label := strings.TrimSpace(c.manufacturer.String + " " + c.model.String)
		if _, ok, err := mapped(ctx, tx, "car", c.id.Int64); err != nil {
			return err
		} else if ok {
			rep.CarsSkipped++
			continue
		}
		owner, ok, err := mapped(ctx, tx, "user", c.userID.Int64)
		if err != nil {
			return err
		}
		if !c.userID.Valid || !ok || owner == 0 { // 0: Konto in v2 gelöscht
			rep.warnf("Fahrzeug %d (%s) übersprungen: Besitzer (v1-Benutzer %d) wurde nicht übernommen.", c.id.Int64, label, c.userID.Int64)
			rep.CarsSkipped++
			continue
		}
		mfr, model := strings.TrimSpace(c.manufacturer.String), strings.TrimSpace(c.model.String)
		if mfr == "" || model == "" {
			rep.warnf("Fahrzeug %d übersprungen: Hersteller oder Modell fehlt.", c.id.Int64)
			rep.CarsSkipped++
			continue
		}
		powerUnit := "PS"
		if c.powerUnit.String == "kW" {
			powerUnit = "kW"
		}
		odoUnit := "km"
		if mu := strings.ToLower(c.mileageUnit.String); mu == "mi" || mu == "miles" {
			odoUnit = "mi"
		}
		fuel := keepKnown(rep, c.id.Int64, label, "Kraftstoff", c.fuel.String, cars.Fuels)
		trans := keepKnown(rep, c.id.Int64, label, "Getriebe", c.transmission.String, cars.Transmissions)
		var mileage any
		if c.mileage.Valid {
			mileage = c.mileage.Float64
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO cars(owner_id, manufacturer, model, year, power_ps, power_unit,
			fuel, transmission, engine_ccm, mileage_km, odo_unit, plate, notes, tax_cents, insurance_cents)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			owner, mfr, model, nullInt(c.year), nullInt(c.power), powerUnit, fuel, trans, nullInt(c.engineSize),
			mileage, odoUnit, strings.TrimSpace(c.plate.String), strings.TrimSpace(c.notes.String),
			cents(c.tax), cents(c.insurance))
		if err != nil {
			return fmt.Errorf("Fahrzeug %d (%s) anlegen: %w", c.id.Int64, label, err)
		}
		newID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := remember(ctx, tx, "car", c.id.Int64, newID); err != nil {
			return err
		}
		rep.CarsImported++
	}
	return nil
}

func keepKnown(rep *Report, id int64, label, what, val string, allowed []string) string {
	val = strings.TrimSpace(val)
	if val == "" || slices.Contains(allowed, val) {
		return val
	}
	rep.warnf("%s %q von %s (v1-Fahrzeug %d) ist in v2 unbekannt und bleibt leer.", what, val, label, id)
	return ""
}

// nullInt rundet auf ganze Zahlen.
func nullInt(n sql.NullFloat64) any {
	if !n.Valid {
		return nil
	}
	return int64(math.Round(n.Float64))
}

func cents(f sql.NullFloat64) any {
	if !f.Valid {
		return nil
	}
	return int64(math.Round(f.Float64 * 100))
}

type v1Refueling struct {
	id, carID              sql.NullInt64
	date                   any // je nach Spaltentyp string oder time.Time
	amount, price, mileage sql.NullFloat64
	partial                sql.NullBool
	notes                  sql.NullString
}

// readRefuelings liest die v1-Tankungen; fehlt die Tabelle, gibt es nichts zu importieren.
func readRefuelings(ctx context.Context, src *sql.DB) ([]v1Refueling, error) {
	var n int
	if err := src.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'refueling'`).Scan(&n); err != nil || n == 0 {
		return nil, err
	}
	rows, err := src.QueryContext(ctx, `SELECT id, carId, date, amount, price, mileage, isPartialRefueling, notes
		FROM refueling ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []v1Refueling
	for rows.Next() {
		var r v1Refueling
		if err := rows.Scan(&r.id, &r.carID, &r.date, &r.amount, &r.price, &r.mileage, &r.partial, &r.notes); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

var v1DateLayouts = []string{"2006-01-02 15:04:05.000", "2006-01-02 15:04:05", "2006-01-02T15:04:05.000Z", time.RFC3339, "2006-01-02"}

// berlinDate liest einen v1-Zeitstempel (UTC) und liefert das Kalenderdatum in
// Deutschland: v1 speicherte Mitternacht lokaler Zeit als 22:00/23:00 UTC des Vortags.
func berlinDate(v any, loc *time.Location) (string, bool) {
	var t time.Time
	switch x := v.(type) {
	case time.Time:
		t = x
	case string:
		ok := false
		for _, l := range v1DateLayouts {
			if p, err := time.ParseInLocation(l, strings.TrimSpace(x), time.UTC); err == nil {
				t, ok = p, true
				break
			}
		}
		if !ok {
			return "", false
		}
	default:
		return "", false
	}
	return t.UTC().In(loc).Format(time.DateOnly), true
}

// carProblem prüft ein zugeordnetes Fahrzeug, bevor Tankungen angehängt werden.
// Ein leerer Text heißt: in Ordnung.
func carProblem(ctx context.Context, tx *sql.Tx, carRows []v1Car, oldID, newID int64) (string, error) {
	if newID == 0 {
		return "wurde in v2 gelöscht", nil
	}
	const foreign = "ist einem Fahrzeug zugeordnet, das fehlt oder nicht zum v1-Besitzer gehört"
	i := slices.IndexFunc(carRows, func(c v1Car) bool { return c.id.Int64 == oldID })
	if i < 0 || !carRows[i].userID.Valid {
		return foreign, nil
	}
	owner, ok, err := mapped(ctx, tx, "user", carRows[i].userID.Int64)
	if err != nil || !ok {
		return foreign, err
	}
	var actual int64
	err = tx.QueryRowContext(ctx, `SELECT owner_id FROM cars WHERE id = ?`, newID).Scan(&actual)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && actual != owner) {
		return foreign, nil
	}
	return "", err
}

func importRefuelings(ctx context.Context, tx *sql.Tx, carRows []v1Car, rows []v1Refueling, rep *Report) error {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return fmt.Errorf("Zeitzone Europe/Berlin: %w", err)
	}
	gate := newCarGate(carRows)
	for _, r := range rows {
		car, carOK, skip, err := gate.check(ctx, tx, r.carID)
		if err != nil {
			return err
		}
		if skip {
			rep.RefuelingsSkipped++
			continue
		}
		if _, ok, err := mapped(ctx, tx, "refueling", r.id.Int64); err != nil {
			return err
		} else if ok {
			rep.RefuelingsSkipped++
			continue
		}
		if !r.carID.Valid || !carOK {
			rep.warnf("Tankung %d übersprungen: Fahrzeug (v1-Fahrzeug %d) wurde nicht übernommen.", r.id.Int64, r.carID.Int64)
			rep.RefuelingsSkipped++
			continue
		}
		date, ok := berlinDate(r.date, loc)
		switch {
		case !ok:
			rep.warnf("Tankung %d übersprungen: Datum %v nicht lesbar.", r.id.Int64, r.date)
		case !dates.InRange(date, dates.NextYear):
			rep.warnf("Tankung %d übersprungen: Datum %s liegt außerhalb des gültigen Bereichs.", r.id.Int64, date)
			ok = false
		case !r.amount.Valid || r.amount.Float64 <= 0:
			rep.warnf("Tankung %d übersprungen: Menge fehlt oder ist nicht positiv.", r.id.Int64)
			ok = false
		case !r.mileage.Valid || r.mileage.Float64 < 0:
			rep.warnf("Tankung %d übersprungen: Kilometerstand fehlt oder ist negativ.", r.id.Int64)
			ok = false
		case r.price.Valid && r.price.Float64 < 0:
			rep.warnf("Tankung %d übersprungen: negativer Preis.", r.id.Int64)
			ok = false
		}
		if !ok {
			rep.RefuelingsSkipped++
			continue
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO refuelings(car_id, date, liters, price_cents, mileage_km, partial, notes)
			VALUES(?, ?, ?, ?, ?, ?, ?)`, car, date, r.amount.Float64, int64(math.Round(r.price.Float64*100)),
			r.mileage.Float64, r.partial.Valid && r.partial.Bool, strings.TrimSpace(r.notes.String))
		if err != nil {
			return fmt.Errorf("Tankung %d anlegen: %w", r.id.Int64, err)
		}
		newID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := remember(ctx, tx, "refueling", r.id.Int64, newID); err != nil {
			return err
		}
		rep.RefuelingsImported++
	}
	gate.warn(rep, "Tankung(en)")
	return nil
}

// carGate prüft je v1-Fahrzeug einmal, ob Daten angehängt werden dürfen, und
// zählt die deshalb übersprungenen Datensätze für die Sammelwarnung.
type carGate struct {
	carRows  []v1Car
	problems map[int64]string
	skipped  map[int64]int
	bad      []int64 // Reihenfolge für die Sammelwarnungen
}

func newCarGate(carRows []v1Car) *carGate {
	return &carGate{carRows: carRows, problems: map[int64]string{}, skipped: map[int64]int{}}
}

// check liefert das v2-Fahrzeug. ok = zugeordnet; skip = wegen eines Problems
// mit dem Fahrzeug überspringen.
func (g *carGate) check(ctx context.Context, tx *sql.Tx, carID sql.NullInt64) (car int64, ok, skip bool, err error) {
	car, ok, err = mapped(ctx, tx, "car", carID.Int64)
	if err != nil || !carID.Valid || !ok {
		return 0, false, false, err
	}
	problem, checked := g.problems[carID.Int64]
	if !checked {
		if problem, err = carProblem(ctx, tx, g.carRows, carID.Int64, car); err != nil {
			return 0, false, false, err
		}
		g.problems[carID.Int64] = problem
		if problem != "" {
			g.bad = append(g.bad, carID.Int64)
		}
	}
	if problem != "" {
		g.skipped[carID.Int64]++
		return 0, false, true, nil
	}
	return car, true, false, nil
}

func (g *carGate) warn(rep *Report, what string) {
	for _, id := range g.bad {
		if g.skipped[id] > 0 {
			rep.warnf("v1-Fahrzeug %d %s: %d %s übersprungen.", id, g.problems[id], g.skipped[id], what)
		}
	}
}
