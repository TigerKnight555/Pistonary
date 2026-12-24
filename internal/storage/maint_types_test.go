package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// 0017 teilt die Bremsen auf und darf an vorhandenen Fahrzeugen weder Einträge
// noch die Auswahl verlieren.
func TestBrakeTypesMigration(t *testing.T) {
	raw, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	raw.SetMaxOpenConns(1)
	db := &DB{DB: raw}
	if err := db.migrateTo(migrations, "migrations", 16); err != nil {
		t.Fatal(err)
	}
	// Art 9 = Beläge, 10 = Scheiben, 17 = Reifenwechsel, 12 = Kühlmittel.
	// Auto 1 hat Einträge, Auto 2 nur Einstellungen.
	for _, q := range []string{
		`INSERT INTO users(id, name, email, password_hash) VALUES(1, 'A', 'a@example.org', 'x')`,
		`INSERT INTO cars(id, owner_id, manufacturer, model) VALUES(1, 1, 'X', 'Y'), (2, 1, 'X', 'Z')`,
		`INSERT INTO visits(id, car_id, date) VALUES(1, 1, '2026-01-01')`,
		`INSERT INTO visit_items(visit_id, type_id, cost_cents) VALUES(1, 9, 100), (1, 17, NULL)`,
		`INSERT INTO car_maintenance_settings(car_id, type_id, tracked, interval_custom, interval_km) VALUES
			(1, 9, 1, 1, 30000), (1, 17, 0, 0, NULL), (1, 12, 0, 0, NULL), (2, 9, 0, 0, NULL), (2, 10, 1, 0, NULL)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := db.migrate(); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := db.QueryRow(`SELECT group_concat(x, ' ') FROM (SELECT s.car_id || ':' || t.key || '=' || ifnull(s.tracked, '-') ||
		ifnull('/' || s.interval_km, '') AS x FROM car_maintenance_settings s JOIN maintenance_types t ON t.id = s.type_id
		ORDER BY s.car_id, t.sort_order)`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	const want = "1:brake_pads_front=-/30000 1:brake_pads_rear=-/30000 1:brake_pads=-/30000 1:coolant=0 1:tire_change=- " +
		"2:brake_pads_front=0 2:brake_discs_front=1 2:brake_pads_rear=0 2:brake_discs_rear=1 2:brake_pads=- 2:brake_discs=-"
	if got != want {
		t.Errorf("Einstellungen:\n%s\nerwartet\n%s", got, want)
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM visit_items WHERE type_id = 9 AND cost_cents = 100`).Scan(&n)
	if n != 1 {
		t.Error("Eintrag verändert")
	}
}
