package importv1

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/cars"
)

// carInfo liest FIN und Farbe aus car.additionalInfo; Unbrauchbares ergibt "".
func carInfo(raw any) (vin, color string) {
	var text []byte
	switch v := raw.(type) {
	case string:
		text = []byte(v)
	case []byte:
		text = v
	}
	var fields map[string]any
	if json.Unmarshal(text, &fields) != nil {
		return "", ""
	}
	for k, v := range fields {
		s, _ := v.(string)
		switch strings.ToLower(k) {
		case "vin":
			vin = strings.TrimSpace(s)
		case "color":
			color = strings.TrimSpace(s)
		}
	}
	return vin, color
}

// importCarInfo füllt leere Felder, auch bei schon übernommenen Fahrzeugen. Je
// Fahrzeug geschieht das einmal (import_map "car_info"): in v2 Geleertes bleibt leer.
func importCarInfo(ctx context.Context, tx *sql.Tx, rows []v1Car, rep *Report) error {
	gate := newCarGate(rows)
	for _, c := range rows {
		vin, color := carInfo(c.additionalInfo)
		if vin == "" && color == "" {
			continue
		}
		if _, done, err := mapped(ctx, tx, "car_info", c.id.Int64); err != nil {
			return err
		} else if done {
			continue
		}
		carID, ok, skip, err := gate.check(ctx, tx, c.id)
		if err != nil {
			return err
		}
		if !ok || skip {
			continue
		}
		if vin != "" {
			if v, valid := cars.NormalizeVIN(vin); valid {
				vin = v
			} else {
				rep.warnf("FIN von v1-Fahrzeug %d ist ungültig und wird nicht übernommen.", c.id.Int64)
				vin = ""
			}
		}
		if r := []rune(color); len(r) > 60 {
			color = string(r[:60])
		}
		if _, err := tx.ExecContext(ctx, `UPDATE cars SET vin = CASE WHEN vin = '' THEN ? ELSE vin END,
			color_name = CASE WHEN color_name = '' THEN ? ELSE color_name END WHERE id = ?`,
			vin, color, carID); err != nil {
			return err
		}
		if err := remember(ctx, tx, "car_info", c.id.Int64, carID); err != nil {
			return err
		}
		rep.CarInfoImported++
	}
	return nil
}
