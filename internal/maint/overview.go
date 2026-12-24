package maint

import (
	"context"
	"database/sql"

	"github.com/TigerKnight555/Pistonary/internal/fuel"
	"github.com/TigerKnight555/Pistonary/internal/prefs"
)

type TypeRef struct {
	ID    int64  `json:"id"`
	Key   string `json:"key"`
	Label string `json:"label"`
	Group string `json:"group"`
	Own   bool   `json:"own"`
}

type DefaultInterval struct {
	Km     *int64 `json:"km"`
	Months *int64 `json:"months"`
}

type Unrecorded struct {
	Mode string  `json:"mode"` // wirksame Annahme
	Own  *string `json:"own"`  // Wert dieser Art, nil = Fahrzeug-Standard
}

type Last struct {
	VisitID    int64    `json:"visitId"`
	Date       string   `json:"date"`
	MileageKm  *float64 `json:"mileageKm"`
	TireSeason *string  `json:"tireSeason"`
}

type TypeStatus struct {
	Type       TypeRef `json:"type"`
	Tracked    bool    `json:"tracked"`
	TrackedOwn *bool   `json:"trackedOwn"` // gespeicherte Auswahl, nil = Standardauswahl
	Applicable bool    `json:"applicable"` // passt zu Kraftstoff und Getriebe
	Status
	Interval        Interval        `json:"interval"`
	DefaultInterval DefaultInterval `json:"defaultInterval"`
	Unrecorded      Unrecorded      `json:"unrecorded"`
	Last            *Last           `json:"last"`
	Count           int             `json:"count"`
	ForecastDate    *string         `json:"forecastDate"` // voraussichtlich fällig, nil = unbekannt
}

type Overview struct {
	CurrentMileageKm float64      `json:"currentMileageKm"`
	KmPerDay         float64      `json:"kmPerDay"` // letzte 12 Monate, 0 = unbekannt
	Types            []TypeStatus `json:"types"`
	Visits           []Visit      `json:"visits"`
	TotalCents       int64        `json:"totalCents"`
}

// Readings liefert alle datierten km-Stände eines Fahrzeugs (Tankungen,
// Werkstatttermine, Ereignisse) und dazu die Tankungen mit Datum und km. Die
// einzige Quelle für den aktuellen Stand (CurrentMileage).
func (s *Store) Readings(ctx context.Context, userID, carID int64) ([]Point, []fuel.Refueling, error) {
	if _, err := s.cars.Access(ctx, userID, carID); err != nil {
		return nil, nil, err
	}
	return s.readings(ctx, carID)
}

func (s *Store) readings(ctx context.Context, carID int64) ([]Point, []fuel.Refueling, error) {
	var points []Point
	var refuelings []fuel.Refueling
	err := query(ctx, s.db, func(r *sql.Rows) error {
		var p Point
		var isFuel bool
		err := r.Scan(&p.Date, &p.MileageKm, &isFuel)
		points = append(points, p)
		if isFuel && p.MileageKm != nil {
			refuelings = append(refuelings, fuel.Refueling{Input: fuel.Input{Date: p.Date, MileageKm: *p.MileageKm}})
		}
		return err
	}, `SELECT date, mileage_km, 1 FROM refuelings WHERE car_id = ?1
		UNION ALL SELECT date, mileage_km, 0 FROM visits WHERE car_id = ?1
		UNION ALL SELECT date, mileage_km, 0 FROM events WHERE car_id = ?1 AND mileage_km IS NOT NULL`, carID)
	return points, refuelings, err
}

// Overview berechnet den Wartungsstand eines Fahrzeugs.
func (s *Store) Overview(ctx context.Context, userID, carID int64, today string) (Overview, error) {
	car, err := s.cars.Get(ctx, userID, carID)
	if err != nil {
		return Overview{}, err
	}
	set, err := prefs.Load(ctx, s.db, userID)
	if err != nil {
		return Overview{}, err
	}
	soon := &Thresholds{Days: set.SoonDays, Km: set.SoonKm}
	types, err := s.CarTypes(ctx, userID, carID)
	if err != nil {
		return Overview{}, err
	}
	settings := map[int64]*Setting{}
	err = query(ctx, s.db, func(r *sql.Rows) error {
		var id int64
		var st Setting
		err := r.Scan(&id, &st.Tracked, &st.IntervalCustom, &st.IntervalKm, &st.IntervalMonths, &st.Active, &st.Unrecorded)
		settings[id] = &st
		return err
	}, `SELECT type_id, tracked, interval_custom, interval_km, interval_months, active, unrecorded
		FROM car_maintenance_settings WHERE car_id = ?`, carID)
	if err != nil {
		return Overview{}, err
	}
	visits, err := s.loadVisits(ctx, `v.car_id = ?`, carID)
	if err != nil {
		return Overview{}, err
	}
	points, refuelings, err := s.readings(ctx, carID)
	if err != nil {
		return Overview{}, err
	}

	out := Overview{Types: []TypeStatus{}, Visits: visits, KmPerDay: fuel.KmPerDay(refuelings, today)}
	records := map[int64][]Record{}
	for _, v := range visits {
		out.TotalCents += v.TotalCents
		for _, it := range v.Items {
			season := ""
			if it.TireSeason != nil {
				season = *it.TireSeason
			}
			records[it.TypeID] = append(records[it.TypeID], Record{VisitID: v.ID, Date: v.Date, MileageKm: v.MileageKm,
				TireSeason: season, DueDate: it.DueDate, DueKm: it.DueKm})
		}
	}
	facts := CarFacts{Fuel: car.Fuel, Transmission: car.Transmission, MileageKm: car.MileageKm, OdoUnit: car.OdoUnit,
		PurchaseDate: car.PurchaseDate, UnrecordedDefault: car.UnrecordedDefault, Recorded: map[string]bool{}}
	out.CurrentMileageKm = CurrentMileage(facts, points)

	for _, t := range types {
		if !t.Own && len(records[t.ID]) > 0 {
			facts.Recorded[t.Key] = true
		}
	}
	for _, t := range types {
		set, recs := settings[t.ID], records[t.ID]
		// Eigene Arten haben nie den Sonderschlüssel einer Standardart.
		ts := TypeStatus{
			Type:            TypeRef{t.ID, t.Key, t.Label, t.Group, t.Own},
			Tracked:         Tracked(facts, t.Key, set, len(recs) > 0),
			Applicable:      Applicable(car.Fuel, car.Transmission, t.Key),
			Interval:        EffectiveInterval(t.IntervalKm, t.IntervalMonths, set),
			DefaultInterval: DefaultInterval{t.IntervalKm, t.IntervalMonths},
			Unrecorded:      Unrecorded{Mode: Mode(facts, set)},
			Status:          Status{Status: StatusNone},
			Count:           len(recs),
		}
		if set != nil {
			ts.TrackedOwn, ts.Unrecorded.Own = set.Tracked, set.Unrecorded
		}
		if ts.Tracked || len(recs) > 0 {
			ts.Status = Evaluate(Evaluation{Car: facts, Key: t.Key, Interval: ts.Interval, Mode: ts.Unrecorded.Mode,
				Records: recs, Points: points, Today: today, Soon: soon})
		}
		if ts.Tracked {
			ts.ForecastDate = Forecast(ts.Status, out.KmPerDay, today)
		}
		if r := latest(recs); r != nil {
			ts.Last = &Last{VisitID: r.VisitID, Date: r.Date, MileageKm: r.MileageKm}
			if r.TireSeason != "" {
				ts.Last.TireSeason = &r.TireSeason
			}
		}
		out.Types = append(out.Types, ts)
	}
	return out, nil
}
