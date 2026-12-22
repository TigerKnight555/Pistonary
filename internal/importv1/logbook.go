package importv1

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/dates"
	"github.com/TigerKnight555/Pistonary/internal/logbook"
)

type v1Event struct {
	id, carID                       sql.NullInt64
	title, description, kind, notes sql.NullString
	date                            any // reines Kalenderdatum
	mileage, cost                   sql.NullFloat64
}

type v1Investment struct {
	id, carID                    sql.NullInt64
	description, category, notes sql.NullString
	date                         any // Zeitstempel (UTC)
	amount                       sql.NullFloat64
}

type v1Log struct {
	events      []v1Event
	investments []v1Investment
}

func readLogbook(ctx context.Context, src *sql.DB) (v1Log, error) {
	var l v1Log
	err := readTable(ctx, src, "car_event", `SELECT id, carId, mileage, title, description, type, notes, date, cost
		FROM car_event ORDER BY id`, func(r *sql.Rows) error {
		var e v1Event
		err := r.Scan(&e.id, &e.carID, &e.mileage, &e.title, &e.description, &e.kind, &e.notes, &e.date, &e.cost)
		l.events = append(l.events, e)
		return err
	})
	if err != nil {
		return l, err
	}
	err = readTable(ctx, src, "investments", `SELECT id, carId, description, category, notes, date, amount
		FROM investments ORDER BY id`, func(r *sql.Rows) error {
		var i v1Investment
		err := r.Scan(&i.id, &i.carID, &i.description, &i.category, &i.notes, &i.date, &i.amount)
		l.investments = append(l.investments, i)
		return err
	})
	return l, err
}

// plainDate liest ein reines Kalenderdatum, ohne es in eine Zeitzone umzurechnen.
func plainDate(v any) (string, bool) {
	switch x := v.(type) {
	case time.Time:
		return x.Format(time.DateOnly), true
	case string:
		s := strings.TrimSpace(x)
		if len(s) >= len(time.DateOnly) {
			s = s[:len(time.DateOnly)]
		}
		_, err := time.Parse(time.DateOnly, s)
		return s, err == nil
	}
	return "", false
}

// pending prüft, ob ein Datensatz eines Fahrzeugs übernommen werden soll. Schon
// Übernommenes bleibt außen vor, auch wenn es in v2 gelöscht wurde.
func pending(ctx context.Context, tx *sql.Tx, gate *carGate, rep *Report, kind, what string, id, carID sql.NullInt64) (car int64, ok bool, err error) {
	car, carOK, skip, err := gate.check(ctx, tx, carID)
	if err != nil || skip {
		return 0, false, err
	}
	if _, done, err := mapped(ctx, tx, kind, id.Int64); err != nil || done {
		return 0, false, err
	}
	if !carOK {
		rep.warnf("%s %d übersprungen: Fahrzeug (v1-Fahrzeug %d) wurde nicht übernommen.", what, id.Int64, carID.Int64)
		return 0, false, nil
	}
	return car, true, nil
}

// insert legt eine Zeile an und merkt sich die Zuordnung.
func insert(ctx context.Context, tx *sql.Tx, kind string, oldID int64, query string, args ...any) error {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("%s %d anlegen: %w", kind, oldID, err)
	}
	newID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	return remember(ctx, tx, kind, oldID, newID)
}

// truncator kürzt Texte eines Datensatzes auf die Grenzen von v2 (in Zeichen)
// und warnt, wenn dabei etwas wegfällt.
func truncator(rep *Report, what string, id int64) func(field, s string, n int) string {
	return func(field, s string, n int) string {
		r := []rune(s)
		if len(r) <= n {
			return s
		}
		rep.warnf("%s %d: %s auf %d Zeichen gekürzt.", what, id, field, n)
		return string(r[:n])
	}
}

func importEvents(ctx context.Context, tx *sql.Tx, carRows []v1Car, rows []v1Event, rep *Report) error {
	gate := newCarGate(carRows)
	for _, e := range rows {
		car, ok, err := pending(ctx, tx, gate, rep, "event", "Ereignis", e.id, e.carID)
		if err != nil {
			return err
		}
		if !ok {
			rep.EventsSkipped++
			continue
		}
		date, ok := plainDate(e.date)
		if !ok {
			rep.warnf("Ereignis %d übersprungen: Datum %v nicht lesbar.", e.id.Int64, e.date)
			rep.EventsSkipped++
			continue
		}
		if !dates.InRange(date, dates.NextYear) {
			rep.warnf("Ereignis %d übersprungen: Datum %s liegt außerhalb des gültigen Bereichs.", e.id.Int64, date)
			rep.EventsSkipped++
			continue
		}
		cut := truncator(rep, "Ereignis", e.id.Int64)
		kind := strings.TrimSpace(e.kind.String)
		if !slices.Contains(logbook.EventTypes, kind) {
			if kind != "" {
				rep.warnf("Ereignis %d: unbekannter Typ %q, als „Sonstiges“ übernommen.", e.id.Int64, kind)
			}
			kind = "other"
		}
		title := strings.TrimSpace(e.title.String)
		if title == "" {
			title = "Ereignis"
		}
		var mileage any
		if e.mileage.Valid && e.mileage.Float64 > 0 {
			mileage = e.mileage.Float64
		}
		var cost any
		switch {
		case e.cost.Valid && e.cost.Float64 < 0:
			rep.warnf("Ereignis %d: negative Kosten nicht übernommen.", e.id.Int64)
		case e.cost.Valid:
			cost = int64(math.Round(e.cost.Float64 * 100))
		}
		if err := insert(ctx, tx, "event", e.id.Int64, `INSERT INTO events(car_id, title, type, date, mileage_km,
			cost_cents, description, notes) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, car, cut("Titel", title, 200), kind, date, mileage, cost,
			cut("Beschreibung", strings.TrimSpace(e.description.String), 2000),
			cut("Notiz", strings.TrimSpace(e.notes.String), 2000)); err != nil {
			return err
		}
		rep.EventsImported++
	}
	gate.warn(rep, "Ereignis(se)")
	return nil
}

func importExpenses(ctx context.Context, tx *sql.Tx, carRows []v1Car, rows []v1Investment, rep *Report) error {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return fmt.Errorf("Zeitzone Europe/Berlin: %w", err)
	}
	gate := newCarGate(carRows)
	for _, i := range rows {
		car, ok, err := pending(ctx, tx, gate, rep, "expense", "Sonstige Ausgabe", i.id, i.carID)
		if err != nil {
			return err
		}
		if !ok {
			rep.ExpensesSkipped++
			continue
		}
		date, ok := berlinDate(i.date, loc)
		switch {
		case !ok:
			rep.warnf("Sonstige Ausgabe %d übersprungen: Datum %v nicht lesbar.", i.id.Int64, i.date)
		case !dates.InRange(date, dates.NextYear):
			rep.warnf("Sonstige Ausgabe %d übersprungen: Datum %s liegt außerhalb des gültigen Bereichs.", i.id.Int64, date)
			ok = false
		case !i.amount.Valid || i.amount.Float64 < 0:
			rep.warnf("Sonstige Ausgabe %d übersprungen: Betrag fehlt oder ist negativ.", i.id.Int64)
			ok = false
		}
		if !ok {
			rep.ExpensesSkipped++
			continue
		}
		cut := truncator(rep, "Sonstige Ausgabe", i.id.Int64)
		category := cut("Kategorie", strings.TrimSpace(i.category.String), 100)
		desc := cut("Beschreibung", strings.TrimSpace(i.description.String), 200)
		if desc == "" {
			if desc = category; desc == "" {
				desc = "Sonstige Kosten"
			}
		}
		if err := insert(ctx, tx, "expense", i.id.Int64, `INSERT INTO expenses(car_id, date, description, category,
			amount_cents, notes) VALUES(?, ?, ?, ?, ?, ?)`, car, date, desc, category,
			int64(math.Round(i.amount.Float64*100)), cut("Notiz", strings.TrimSpace(i.notes.String), 2000)); err != nil {
			return err
		}
		rep.ExpensesImported++
	}
	gate.warn(rep, "sonstige Ausgabe(n)")
	return nil
}
