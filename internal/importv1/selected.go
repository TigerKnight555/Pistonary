package importv1

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/TigerKnight555/Pistonary/internal/prefs"
)

// readSelected liefert je v1-Benutzer das gewählte v1-Fahrzeug. Fehlt die
// Spalte, gibt es nichts zu übernehmen.
func readSelected(ctx context.Context, src *sql.DB) (map[int64]int64, error) {
	var n int
	err := src.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('users') WHERE name = 'selectedCarId'`).Scan(&n)
	if err != nil || n == 0 {
		return nil, err
	}
	rows, err := src.QueryContext(ctx, `SELECT id, CAST(selectedCarId AS INTEGER) FROM users WHERE selectedCarId IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var user, car int64
		if err := rows.Scan(&user, &car); err != nil {
			return nil, err
		}
		out[user] = car
	}
	return out, rows.Err()
}

// importSelected setzt die Einstellung „gewähltes Fahrzeug“, je Benutzer einmal
// und nur, solange in v2 noch keines gewählt ist.
func importSelected(ctx context.Context, tx *sql.Tx, selected map[int64]int64) error {
	for oldUser, oldCar := range selected {
		user, ok, err := mapped(ctx, tx, "user", oldUser)
		if err != nil {
			return err
		}
		car, carOK, err := mapped(ctx, tx, "car", oldCar)
		if err != nil {
			return err
		}
		_, done, err := mapped(ctx, tx, "selected_car", oldUser)
		if err != nil {
			return err
		}
		if done || !ok || !carOK || user == 0 || car == 0 {
			continue
		}
		var owner int64
		err = tx.QueryRowContext(ctx, `SELECT owner_id FROM cars WHERE id = ?`, car).Scan(&owner)
		if errors.Is(err, sql.ErrNoRows) || err == nil && owner != user {
			continue
		}
		if err != nil {
			return err
		}
		set, err := prefs.Load(ctx, tx, user)
		if err != nil {
			return err
		}
		if set.SelectedCarID == nil {
			patch := map[string]json.RawMessage{"selectedCarId": json.RawMessage(strconv.FormatInt(car, 10))}
			if _, err := prefs.Save(ctx, tx, user, patch); err != nil {
				return err
			}
		}
		if err := remember(ctx, tx, "selected_car", oldUser, car); err != nil {
			return err
		}
	}
	return nil
}
