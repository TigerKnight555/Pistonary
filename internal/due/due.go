// Package due sammelt, was bei den eigenen und geteilten Fahrzeugen eines Benutzers ansteht: die
// gemeinsame Grundlage für Discord-Erinnerungen und Kalender-Feed. Nichts wird
// gespeichert, alles kommt aus den Berechnungen der Fachpakete.
package due

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/garage"
	"github.com/TigerKnight555/Pistonary/internal/maint"
	"github.com/TigerKnight555/Pistonary/internal/prefs"
	"github.com/TigerKnight555/Pistonary/internal/todos"
)

const (
	CategoryMaint = "maint"
	CategoryTodo  = "todo"
	CategoryTire  = "tire"

	StageNone    = 0
	StageSoon    = 1
	StageOverdue = 2
)

type Entry struct {
	Category string
	Key      string // bleibt für denselben Eintrag gleich
	Cycle    string // neu, sobald die Fälligkeit neu beginnt
	Stage    int
	Car      string // Hersteller und Modell, ohne Kennzeichen
	Title    string
	Detail   string
	Date     string // JJJJ-MM-TT, leer = ohne Termin
	// Estimated: Date ist aus der Fahrleistung geschätzt.
	Estimated bool
}

type Source struct {
	db     *sql.DB
	cars   *cars.Store
	maint  *maint.Store
	todos  *todos.Store
	garage *garage.Store
}

func New(db *sql.DB) *Source {
	c := cars.NewStore(db)
	m := maint.NewStore(db, c)
	return &Source{db: db, cars: c, maint: m, todos: todos.NewStore(db, c, m), garage: garage.NewStore(db, c, m)}
}

func german(date string) string {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return t.Format("02.01.2006")
}

// Collect liefert alle Einträge; today ist der Tag in der Zeitzone des Servers.
func (s *Source) Collect(ctx context.Context, userID int64, today string) ([]Entry, error) {
	set, err := prefs.Load(ctx, s.db, userID)
	if err != nil {
		return nil, err
	}
	day, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return nil, err
	}
	soon := day.AddDate(0, 0, set.SoonDays).Format(time.DateOnly)
	list, err := s.cars.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, c := range list {
		name := c.Manufacturer + " " + c.Model
		car := strconv.FormatInt(c.ID, 10)

		start := len(out)
		ov, err := s.maint.Overview(ctx, userID, c.ID, today)
		if errors.Is(err, apperr.ErrNotFound) {
			continue // Freigabe oder Fahrzeug inzwischen weg
		}
		if err != nil {
			return nil, err
		}
		for _, t := range ov.Types {
			if !t.Tracked || !t.Interval.Active || t.Status.Status == maint.StatusNone {
				continue
			}
			e := Entry{Category: CategoryMaint, Car: name, Title: t.Type.Label, Cycle: "none",
				Key: "maint-" + car + "-" + strconv.FormatInt(t.Type.ID, 10)}
			if t.Last != nil {
				e.Cycle = "v" + strconv.FormatInt(t.Last.VisitID, 10) + ":" + t.Last.Date
			}
			// Ein verschobener Termin ist ein neuer Zyklus. Ohne Eintrag und
			// Kaufdatum wandert er täglich mit und zählt nicht.
			if t.DueDate != nil && (t.Last != nil || c.PurchaseDate != nil && *c.PurchaseDate != "") {
				e.Cycle += "|" + *t.DueDate
			}
			switch t.Status.Status {
			case maint.StatusSoon:
				e.Stage = StageSoon
			case maint.StatusOverdue:
				e.Stage = StageOverdue
			}
			switch {
			case t.DueDate != nil:
				e.Date = *t.DueDate
				e.Detail = "fällig am " + german(e.Date)
			case t.ForecastDate != nil:
				e.Date, e.Estimated = *t.ForecastDate, true
				e.Detail = "voraussichtlich um den " + german(e.Date)
			}
			if km := t.RemainingKm; km != nil {
				v, unit := *km, "km"
				if c.OdoUnit == "mi" {
					v, unit = v/1.609344, "mi"
				}
				part := fmt.Sprintf("noch %.0f %s", v, unit)
				if v <= 0 {
					part = fmt.Sprintf("%.0f %s überschritten", -v, unit)
				}
				if e.Detail != "" {
					e.Detail += ", "
				}
				e.Detail += part
			}
			out = append(out, e)
		}

		notes, err := s.todos.List(ctx, userID, c.ID)
		if errors.Is(err, apperr.ErrNotFound) {
			out = out[:start] // Zugriff inzwischen weg: nichts von diesem Fahrzeug
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, t := range notes {
			if t.Until == nil {
				continue
			}
			e := Entry{Category: CategoryTodo, Car: name, Title: t.Title, Date: *t.Until, Cycle: *t.Until,
				Key: "todo-" + strconv.FormatInt(t.ID, 10) + "-" + t.CreatedAt, Detail: "bis " + german(*t.Until)}
			switch {
			case *t.Until <= today:
				e.Stage = StageOverdue
			case *t.Until <= soon:
				e.Stage = StageSoon
			}
			out = append(out, e)
		}

		tires, err := s.garage.Tires(ctx, userID, c.ID, today)
		if errors.Is(err, apperr.ErrNotFound) {
			out = out[:start]
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, t := range tires.Sets {
			// Je Art (Alter, Profil) zählt die dringendste Warnung.
			worst := map[string]Entry{}
			for _, w := range t.Warnings {
				stage := StageSoon
				if w.Level == maint.StatusOverdue {
					stage = StageOverdue
				}
				if stage > worst[w.Kind].Stage {
					worst[w.Kind] = Entry{Category: CategoryTire, Car: name, Title: t.Name, Detail: w.Text, Stage: stage,
						Key: "tire-" + strconv.FormatInt(t.ID, 10) + "-" + w.Kind, Cycle: "dot" + t.DOT}
				}
			}
			for _, k := range []string{"dot", "tread"} {
				if e, ok := worst[k]; ok {
					out = append(out, e)
				}
			}
		}
	}
	return out, nil
}
