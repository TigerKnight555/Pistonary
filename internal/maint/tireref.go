package maint

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// SetRef ist der Verweis einer Position auf einen Reifensatz. Given unterscheidet
// "kein Satz" (null) vom fehlenden Schlüssel eines älteren Clients.
type SetRef struct {
	ID    *int64
	Given bool
}

func (r *SetRef) UnmarshalJSON(b []byte) error {
	r.Given = true
	return json.Unmarshal(b, &r.ID)
}

func (r SetRef) MarshalJSON() ([]byte, error) { return json.Marshal(r.ID) }

// resolveTireSets prüft die gewählten Reifensätze (nur die des Fahrzeugs),
// übernimmt deren Saison und erhält beim Bearbeiten die gespeicherte Zuordnung,
// wenn der Schlüssel fehlt. Aufruf vor dem Öffnen der Transaktion.
func (s *Store) resolveTireSets(ctx context.Context, carID, visitID int64, types map[int64]Type, items []ItemInput) error {
	seasons := map[int64]string{}
	err := query(ctx, s.db, func(r *sql.Rows) error {
		var id int64
		var season string
		err := r.Scan(&id, &season)
		seasons[id] = season
		return err
	}, `SELECT id, season FROM tire_sets WHERE car_id = ?`, carID)
	if err != nil {
		return err
	}
	stored := map[int64]int64{} // Wartungsart -> Satz
	if visitID != 0 {
		err = query(ctx, s.db, func(r *sql.Rows) error {
			var typeID, setID int64
			err := r.Scan(&typeID, &setID)
			stored[typeID] = setID
			return err
		}, `SELECT type_id, tire_set_id FROM visit_items WHERE visit_id = ? AND tire_set_id IS NOT NULL`, visitID)
		if err != nil {
			return err
		}
	}
	for i := range items {
		it := &items[i]
		isChange := types[it.TypeID].Key == KeyTireChange && !types[it.TypeID].Custom
		if !it.TireSetID.Given {
			// Nur erhalten, wenn die Saison noch dazu passt.
			if id, ok := stored[it.TypeID]; ok && (it.TireSeason == nil || *it.TireSeason == seasons[id]) {
				it.TireSetID.ID = &id
			}
		}
		if it.TireSetID.ID == nil {
			continue
		}
		season, ok := seasons[*it.TireSetID.ID]
		if !ok {
			return apperr.Invalid("Unbekannter Reifensatz.")
		}
		if isChange {
			it.TireSeason = &season
		}
	}
	return nil
}
