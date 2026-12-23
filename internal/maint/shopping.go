package maint

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"
)

// normNo vergleicht Teilenummern ohne Leerzeichen, Trennzeichen und Großschreibung.
func normNo(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, strings.ToLower(s))
}

// samePart: Haben beide eine Nummer, entscheidet sie, sonst die Bezeichnung.
func samePart(name, partNo string, p Part) bool {
	a, b := normNo(partNo), normNo(p.PartNo)
	if a != "" && b != "" {
		return a == b
	}
	name = strings.TrimSpace(name)
	return name != "" && strings.EqualFold(name, strings.TrimSpace(p.Name))
}

// addedParts sind die Teile, die der Termin vorher nicht hatte: Erneutes
// Speichern hakt nichts ab, was inzwischen neu auf der Liste steht.
func addedParts(had, now []Part) []Part {
	return slices.DeleteFunc(slices.Clone(now), func(p Part) bool {
		return slices.ContainsFunc(had, func(h Part) bool {
			return samePart(h.Name, h.PartNo, p)
		})
	})
}

// backdated: ein mehr als 30 Tage zurückliegender Termin ist ein Nachtrag und
// sagt nichts darüber, was von der heutigen Liste gebraucht wird.
func backdated(date string, now time.Time) bool {
	return date < now.AddDate(0, 0, -30).Format(time.DateOnly)
}

// tickShopping hakt offene Einträge der Einkaufsliste ab, die verbaut wurden.
func tickShopping(ctx context.Context, tx *sql.Tx, carID int64, parts []Part) error {
	if len(parts) == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, name, part_no FROM shopping_items WHERE car_id = ? AND done = 0`, carID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		var name, partNo string
		if err := rows.Scan(&id, &name, &partNo); err != nil {
			return err
		}
		if slices.ContainsFunc(parts, func(p Part) bool { return samePart(name, partNo, p) }) {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE shopping_items SET done = 1 WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}
