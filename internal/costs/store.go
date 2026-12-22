package costs

import (
	"context"

	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/fuel"
	"github.com/TigerKnight555/Pistonary/internal/maint"
)

// Store sammelt die Ausgaben aus den Fachpaketen; diese prüfen den Zugriff.
type Store struct {
	cars  *cars.Store
	fuel  *fuel.Store
	maint *maint.Store
}

func NewStore(c *cars.Store, f *fuel.Store, m *maint.Store) *Store {
	return &Store{cars: c, fuel: f, maint: m}
}

func (s *Store) Summary(ctx context.Context, userID, carID int64, months int, today string) (Summary, error) {
	car, err := s.cars.Get(ctx, userID, carID)
	if err != nil {
		return Summary{}, err
	}
	refs, err := s.fuel.List(ctx, userID, carID)
	if err != nil {
		return Summary{}, err
	}
	visits, err := s.maint.Visits(ctx, userID, carID)
	if err != nil {
		return Summary{}, err
	}
	in := Input{TaxCents: car.TaxCents, InsuranceCents: car.InsuranceCents, PurchaseDate: car.PurchaseDate}
	for _, r := range refs {
		km := r.MileageKm
		in.Entries = append(in.Entries, Entry{Category: Fuel, Date: r.Date, Cents: r.PriceCents, MileageKm: &km})
	}
	for _, v := range visits {
		in.Entries = append(in.Entries, Entry{Category: Maintenance, Date: v.Date, Cents: v.TotalCents})
	}
	return Compute(in, months, today), nil
}
