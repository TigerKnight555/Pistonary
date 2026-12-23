package costs

import (
	"context"
	"slices"

	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/fuel"
	"github.com/TigerKnight555/Pistonary/internal/logbook"
	"github.com/TigerKnight555/Pistonary/internal/maint"
)

// Store sammelt die Ausgaben aus den Fachpaketen; diese prüfen den Zugriff.
type Store struct {
	cars  *cars.Store
	fuel  *fuel.Store
	maint *maint.Store
	log   *logbook.Store
}

func NewStore(c *cars.Store, f *fuel.Store, m *maint.Store, l *logbook.Store) *Store {
	return &Store{cars: c, fuel: f, maint: m, log: l}
}

// load liest Fahrzeug, Tankungen und alle Ausgaben.
func (s *Store) load(ctx context.Context, userID, carID int64) (cars.Car, []fuel.Refueling, Input, error) {
	var in Input
	car, err := s.cars.Get(ctx, userID, carID)
	if err != nil {
		return car, nil, in, err
	}
	refs, err := s.fuel.List(ctx, userID, carID)
	if err != nil {
		return car, nil, in, err
	}
	visits, err := s.maint.Visits(ctx, userID, carID)
	if err != nil {
		return car, nil, in, err
	}
	events, err := s.log.Events(ctx, userID, carID)
	if err != nil {
		return car, nil, in, err
	}
	expenses, err := s.log.Expenses(ctx, userID, carID)
	if err != nil {
		return car, nil, in, err
	}
	in = Input{TaxCents: car.TaxCents, InsuranceCents: car.InsuranceCents, PurchaseDate: car.PurchaseDate}
	for _, r := range refs {
		km := r.MileageKm
		in.Entries = append(in.Entries, Entry{Category: Fuel, Date: r.Date, Cents: r.PriceCents, MileageKm: &km})
	}
	for _, v := range visits {
		in.Entries = append(in.Entries, Entry{Category: Maintenance, Date: v.Date, Cents: v.TotalCents})
	}
	// Ereignisse ohne Kosten zählen für den Besitzzeitraum trotzdem mit.
	for _, e := range events {
		var cents int64
		if e.CostCents != nil {
			cents = *e.CostCents
		}
		in.Entries = append(in.Entries, Entry{Category: Events, Date: e.Date, Cents: cents})
	}
	for _, e := range expenses {
		in.Entries = append(in.Entries, Entry{Category: Expenses, Date: e.Date, Cents: *e.AmountCents})
	}
	return car, refs, in, nil
}

func (s *Store) Summary(ctx context.Context, userID, carID int64, months int, today string) (Summary, error) {
	_, _, in, err := s.load(ctx, userID, carID)
	if err != nil {
		return Summary{}, err
	}
	return Compute(in, months, today), nil
}

// SincePurchase sind alle Kosten seit dem Kaufdatum (ohne Kaufdatum: alle).
func (s *Store) SincePurchase(ctx context.Context, userID, carID int64, today string) (Summary, error) {
	_, _, in, err := s.load(ctx, userID, carID)
	if err != nil {
		return Summary{}, err
	}
	if in.PurchaseDate != nil {
		in.Entries = slices.DeleteFunc(in.Entries, func(e Entry) bool { return e.Date < *in.PurchaseDate })
	}
	return Compute(in, 0, today), nil
}

// Years ist die Jahresübersicht, neuestes Jahr zuerst.
func (s *Store) Years(ctx context.Context, userID, carID int64, today string) ([]Year, error) {
	car, refs, in, err := s.load(ctx, userID, carID)
	if err != nil {
		return nil, err
	}
	points, _, err := s.maint.Readings(ctx, userID, carID)
	if err != nil {
		return nil, err
	}
	return ComputeYears(in, History{PurchaseKm: car.MileageKm, Points: points, Refuelings: refs}, today), nil
}
