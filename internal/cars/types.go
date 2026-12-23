package cars

// Eigene Wartungsarten gehören einem Benutzer, nicht einem Fahrzeug. Bei
// geteilten Fahrzeugen regelt allein diese Datei, wer welche Art sieht:
//   - Sichtbar und wählbar sind an einem Fahrzeug die Standardarten, die eigenen
//     Arten und alle, die an diesem Fahrzeug verwendet oder überwacht werden
//     (UsedTypes). Andere private Arten bleiben unsichtbar.
//   - Ändern und löschen kann eine Art nur, wer sie angelegt hat.
//   - Verliert jemand den Zugriff, bekommt der Besitzer für das Verwendete eine
//     eigene Kopie (AdoptTypes): Einträge behalten ihre Bezeichnung, und nichts
//     hängt mehr an einem fremden Konto.

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// UsedTypes sind die am Fahrzeug ?1 verwendeten oder überwachten Arten.
const UsedTypes = `SELECT i.type_id FROM visit_items i JOIN visits v ON v.id = i.visit_id WHERE v.car_id = ?1
	UNION SELECT type_id FROM car_maintenance_settings WHERE car_id = ?1 AND tracked = 1
	UNION SELECT type_id FROM todos WHERE car_id = ?1 AND type_id IS NOT NULL
	UNION SELECT type_id FROM catalog_parts WHERE car_id = ?1 AND type_id IS NOT NULL
	UNION SELECT type_id FROM shopping_items WHERE car_id = ?1 AND type_id IS NOT NULL`

type customType struct {
	id, owner  int64
	label, grp string
	km, months sql.NullInt64
}

func customTypes(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]customType, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []customType
	for rows.Next() {
		var t customType
		if err := rows.Scan(&t.id, &t.owner, &t.label, &t.grp, &t.km, &t.months); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AdoptTypes überträgt am Fahrzeug verwendete Arten von Benutzern ohne Zugriff
// an den Besitzer.
func AdoptTypes(ctx context.Context, tx *sql.Tx, carID int64) error {
	foreign, err := customTypes(ctx, tx, `SELECT t.id, c.owner_id, t.label, t.grp, t.interval_km, t.interval_months
		FROM maintenance_types t, cars c WHERE c.id = ?1 AND t.id IN (`+UsedTypes+`) AND t.user_id <> c.owner_id
		AND t.user_id NOT IN (SELECT user_id FROM car_shares WHERE car_id = ?1) ORDER BY t.id`, carID)
	if err != nil {
		return err
	}
	for _, t := range foreign {
		id, err := ownerType(ctx, tx, carID, t)
		if err != nil {
			return err
		}
		for _, q := range []string{
			`UPDATE visit_items SET type_id = ?1 WHERE type_id = ?2 AND visit_id IN (SELECT id FROM visits WHERE car_id = ?3)`,
			`UPDATE todos SET type_id = ?1 WHERE type_id = ?2 AND car_id = ?3`,
			`UPDATE catalog_parts SET type_id = ?1 WHERE type_id = ?2 AND car_id = ?3`,
			`UPDATE shopping_items SET type_id = ?1 WHERE type_id = ?2 AND car_id = ?3`,
			`UPDATE OR REPLACE car_maintenance_settings SET type_id = ?1 WHERE type_id = ?2 AND car_id = ?3`,
			// Schon gemeldete Fälligkeiten nicht erneut melden.
			`UPDATE OR IGNORE discord_sent SET item_key = 'maint-' || ?3 || '-' || ?1 WHERE item_key = 'maint-' || ?3 || '-' || ?2`,
		} {
			if _, err := tx.ExecContext(ctx, q, id, t.id, carID); err != nil {
				return err
			}
		}
	}
	return nil
}

// ownerType liefert die Art des Besitzers, die t ersetzt: eine gleiche oder
// eine neue Kopie.
func ownerType(ctx context.Context, tx *sql.Tx, carID int64, t customType) (int64, error) {
	existing, err := customTypes(ctx, tx, `SELECT id, ifnull(user_id, 0), label, grp, interval_km, interval_months
		FROM maintenance_types WHERE user_id = ? OR user_id IS NULL`, t.owner)
	if err != nil {
		return 0, err
	}
	// Gesucht wird unter „Name“, „Name (2)“, …: die erste passende Art des
	// Besitzers oder sonst der erste freie Name.
	label := t.label
	for n := 2; ; n++ {
		i := slices.IndexFunc(existing, func(e customType) bool { return strings.EqualFold(e.label, label) })
		if i < 0 {
			break
		}
		if e := existing[i]; e.owner == t.owner && e.km == t.km && e.months == t.months {
			// Stünden beide in einem Termin, wäre die Art dort danach doppelt.
			var both bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM visit_items a JOIN visit_items b ON b.visit_id = a.visit_id
				JOIN visits v ON v.id = a.visit_id WHERE v.car_id = ? AND a.type_id = ? AND b.type_id = ?)`,
				carID, t.id, e.id).Scan(&both); err != nil {
				return 0, err
			}
			if !both {
				return e.id, nil
			}
		}
		base := []rune(t.label)
		label = fmt.Sprintf("%s (%d)", string(base[:min(len(base), 94)]), n)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO maintenance_types(key, label, grp, interval_km, interval_months, sort_order, user_id)
		VALUES('', ?, ?, ?, ?, 1000, ?)`, label, t.grp, t.km, t.months, t.owner)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE maintenance_types SET key = 'custom_' || id WHERE id = ?`, id)
	return id, err
}

// leaveAll beendet alle Freigaben an userID (Kontolöschung) und sichert dabei
// dessen Arten für die Besitzer.
func leaveAll(ctx context.Context, tx *sql.Tx, userID int64) error {
	rows, err := tx.QueryContext(ctx, `DELETE FROM car_shares WHERE user_id = ? RETURNING car_id`, userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, id := range ids {
		if err := AdoptTypes(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}
