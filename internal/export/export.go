// Package export liefert die eigenen Daten eines Benutzers als JSON: die eigenen
// Fahrzeuge (samt Einträgen von Mitbenutzern), nicht die mit ihm geteilten.
package export

import (
	"context"
	"database/sql"
	"encoding/json"
	"mime"
	"net/http"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

type row = map[string]any

const (
	ownCars  = `(SELECT id FROM cars WHERE owner_id = ?)`
	ownCars1 = `(SELECT id FROM cars WHERE owner_id = ?1)`
	// usedTypes sind die an eigenen Fahrzeugen verwendeten Arten.
	usedTypes = `SELECT i.type_id FROM visit_items i JOIN visits v ON v.id = i.visit_id WHERE v.car_id IN ` + ownCars1 + `
		UNION SELECT type_id FROM car_maintenance_settings WHERE tracked = 1 AND car_id IN ` + ownCars1 + `
		UNION SELECT type_id FROM todos WHERE car_id IN ` + ownCars1 + ` AND type_id IS NOT NULL
		UNION SELECT type_id FROM catalog_parts WHERE car_id IN ` + ownCars1 + ` AND type_id IS NOT NULL
		UNION SELECT type_id FROM shopping_items WHERE car_id IN ` + ownCars1 + ` AND type_id IS NOT NULL`
)

// Die Abfragen nehmen alle Spalten, damit neue Felder von selbst mitkommen. Nur
// bei users steht die Liste fest: der Passwort-Hash gehört nie hinein.
var tables = map[string]string{
	"cars": `SELECT * FROM cars WHERE owner_id = ? ORDER BY id`,
	// Dazu die Arten von Mitbenutzern, die an eigenen Fahrzeugen vorkommen.
	"maintenanceTypes": `SELECT * FROM maintenance_types WHERE user_id = ?1 OR user_id IS NOT NULL AND id IN (` + usedTypes + `)
		ORDER BY id`,
	// Nie Einstellungen zu ungenutzten privaten Arten von Mitbenutzern.
	"carMaintenanceSettings": `SELECT s.*, t.key AS type_key, t.label AS type_label FROM car_maintenance_settings s
		JOIN maintenance_types t ON t.id = s.type_id WHERE s.car_id IN ` + ownCars1 + `
		AND (t.user_id IS NULL OR t.user_id = ?1 OR t.id IN (` + usedTypes + `)) ORDER BY s.car_id, s.type_id`,
	"refuelings": `SELECT * FROM refuelings WHERE car_id IN ` + ownCars + ` ORDER BY car_id, date, id`,
	"visits":     `SELECT * FROM visits WHERE car_id IN ` + ownCars + ` ORDER BY car_id, date, id`,
	"events":     `SELECT * FROM events WHERE car_id IN ` + ownCars + ` ORDER BY car_id, date, id`,
	"expenses":   `SELECT * FROM expenses WHERE car_id IN ` + ownCars + ` ORDER BY car_id, date, id`,
	"todos":      `SELECT * FROM todos WHERE car_id IN ` + ownCars + ` ORDER BY car_id, id`,
	"tireSets":   `SELECT * FROM tire_sets WHERE car_id IN ` + ownCars + ` ORDER BY car_id, id`,
	"equipment":  `SELECT * FROM car_equipment WHERE car_id IN ` + ownCars + ` ORDER BY car_id, id`,
	"valuations": `SELECT * FROM car_valuations WHERE car_id IN ` + ownCars + ` ORDER BY car_id, date, id`,

	"catalogParts":  `SELECT * FROM catalog_parts WHERE car_id IN ` + ownCars + ` ORDER BY car_id, id`,
	"shoppingItems": `SELECT * FROM shopping_items WHERE car_id IN ` + ownCars + ` ORDER BY car_id, id`,
	// Nur die Angaben zu Bildern und Belegen, keine Bilddaten.
	"attachments": `SELECT id, car_id, visit_id, kind, content_type, size_bytes, created_at FROM attachments
		WHERE car_id IN ` + ownCars + ` ORDER BY car_id, id`,
}

const (
	visitItems = `SELECT i.*, t.key AS type_key, t.label AS type_label FROM visit_items i
		JOIN maintenance_types t ON t.id = i.type_id
		WHERE i.visit_id IN (SELECT id FROM visits WHERE car_id IN ` + ownCars + `) ORDER BY i.id`
	partNumbers = `SELECT * FROM catalog_part_numbers
		WHERE part_id IN (SELECT id FROM catalog_parts WHERE car_id IN ` + ownCars + `) ORDER BY id`
	visitParts = `SELECT * FROM visit_parts
		WHERE visit_id IN (SELECT id FROM visits WHERE car_id IN ` + ownCars + `) ORDER BY id`
)

func query(ctx context.Context, db *sql.DB, q string, args ...any) ([]row, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []row{}
	for rows.Next() {
		values, refs := make([]any, len(cols)), make([]any, len(cols))
		for i := range values {
			refs[i] = &values[i]
		}
		if err := rows.Scan(refs...); err != nil {
			return nil, err
		}
		r := row{}
		for i, c := range cols {
			r[c] = values[i]
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Collect stellt alle Daten des Benutzers zusammen (ohne Bilder).
func Collect(ctx context.Context, db *sql.DB, userID int64) (map[string]any, error) {
	users, err := query(ctx, db, `SELECT id, name, email, is_admin, settings, created_at FROM users WHERE id = ?`, userID)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"format": 1, "exportedAt": time.Now().UTC().Format(time.RFC3339)}
	if len(users) == 1 {
		if s, ok := users[0]["settings"].(string); ok && json.Valid([]byte(s)) {
			users[0]["settings"] = json.RawMessage(s)
		}
		out["user"] = users[0]
	}
	for name, q := range tables {
		if out[name], err = query(ctx, db, q, userID); err != nil {
			return nil, err
		}
	}
	for _, c := range out["cars"].([]row) {
		if s, ok := c["vin_data"].(string); ok && json.Valid([]byte(s)) {
			c["vin_data"] = json.RawMessage(s)
		}
	}
	numbers, err := query(ctx, db, partNumbers, userID)
	if err != nil {
		return nil, err
	}
	parts := map[any]row{}
	for _, p := range out["catalogParts"].([]row) {
		p["numbers"] = []row{}
		parts[p["id"]] = p
	}
	for _, n := range numbers {
		if p := parts[n["part_id"]]; p != nil {
			p["numbers"] = append(p["numbers"].([]row), n)
		}
	}
	for _, r := range out["refuelings"].([]row) {
		delete(r, "idem_key")
	}
	visits := out["visits"].([]row)
	byID := map[any]row{}
	for _, v := range visits {
		delete(v, "idem_key") // nur für Wiederholungen, keine Nutzerangabe
		v["items"], v["parts"] = []row{}, []row{}
		byID[v["id"]] = v
	}
	for key, q := range map[string]string{"items": visitItems, "parts": visitParts} {
		children, err := query(ctx, db, q, userID)
		if err != nil {
			return nil, err
		}
		for _, c := range children {
			if v := byID[c["visit_id"]]; v != nil {
				v[key] = append(v[key].([]row), c)
			}
		}
	}
	return out, nil
}

// Routes registriert GET /api/export.
func Routes(mux httpx.Router, db *sql.DB, require func(http.Handler) http.Handler) {
	mux.Handle("GET /api/export", require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFrom(r.Context())
		data, err := Collect(r.Context(), db, u.ID)
		if err != nil {
			httpx.WriteAppError(w, err)
			return
		}
		name := "pistonary-export-" + time.Now().Format(time.DateOnly) + ".json"
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, data)
	})))
}
