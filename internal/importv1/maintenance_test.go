package importv1

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

func newV1WithMaintenance(t *testing.T) string {
	t.Helper()
	path := newV1(t)
	src := openSQLite(t, path)
	defer src.Close()
	for _, s := range []string{
		`CREATE TABLE maintenance (id INTEGER PRIMARY KEY, carId INTEGER, type TEXT, name TEXT, description TEXT, lastPerformed datetime, lastMileage INTEGER, cost decimal(10,2), location TEXT, notes TEXT, maintenanceTypeId INTEGER)`,
		`CREATE TABLE maintenance_types (id INTEGER PRIMARY KEY, name TEXT, default_time_interval INTEGER, default_mileage_interval INTEGER, is_standard BOOLEAN, category TEXT)`,
		`CREATE TABLE car_maintenance_intervals (id INTEGER PRIMARY KEY, car_id INTEGER, maintenance_type_id INTEGER, time_interval INTEGER, mileage_interval INTEGER, is_active BOOLEAN)`,
		`INSERT INTO maintenance_types VALUES(1,'Zündkerzen (Benziner)',48,60000,1,NULL),(2,'Glühkerzen (Diesel)',72,120000,1,NULL),(3,'Klimaservice',24,NULL,0,NULL)`,
		`INSERT INTO maintenance VALUES
			(1,10,'engine_oil','Motoröl','Beschr',  '2025-12-31 23:00:00.000',50000,79.9,'ATU','Notiz',NULL),
			(2,10,'tire_change','Reifenwechsel auf Winterreifen',NULL,'2025-10-10 12:00:00.000',NULL,NULL,'Selbst gemacht',NULL,NULL),
			(3,10,'flux','Fluxkompensator',NULL,'2025-05-01 12:00:00.000',1,NULL,'',NULL,NULL),
			(4,10,'other','Klimaservice',NULL,'2025-05-02 12:00:00.000',2,NULL,NULL,NULL,3),
			(5,999,'coolant','x',NULL,'2025-05-02 12:00:00.000',2,NULL,NULL,NULL,NULL)`,
		`INSERT INTO car_maintenance_intervals VALUES(1,10,1,36,30000,1),(2,10,2,NULL,NULL,0),(3,10,3,12,NULL,1)`,
		`UPDATE car SET useIndividualIntervals = 1 WHERE id = 10`,
	} {
		if _, err := src.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestMaintenanceImport(t *testing.T) {
	ctx := context.Background()
	dst := storagetest.Open(t)
	path := newV1WithMaintenance(t)
	rep, err := Run(ctx, dst.DB, testFiles(t), path, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.VisitsImported != 4 || rep.VisitsSkipped != 1 {
		t.Fatalf("Report: %+v", rep)
	}
	str := func(query string) string {
		t.Helper()
		var s string
		if err := dst.QueryRow(query).Scan(&s); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return s
	}
	item := `SELECT v.date || '|' || v.performed_by || '|' || v.shop || '|' || ifnull(v.mileage_km,'-') || '|' || v.notes
		|| '|' || t.key || '|' || i.title || '|' || ifnull(i.cost_cents,'-') || '|' || ifnull(i.tire_season,'-')
		FROM visits v JOIN visit_items i ON i.visit_id = v.id JOIN maintenance_types t ON t.id = i.type_id
		JOIN import_map m ON m.kind = 'maintenance' AND m.new_id = v.id WHERE m.old_id = `
	for old, want := range map[string]string{
		"1": "2026-01-01|shop|ATU|50000.0|Beschr\nNotiz|oil_change||7990|-",
		"2": "2025-10-10|self||-||tire_change||-|winter",
		"3": "2025-05-01|self||1.0||other|Fluxkompensator|-|-",
	} {
		if got := str(item + old); got != want {
			t.Errorf("Wartung %s: %q, erwartet %q", old, got, want)
		}
	}
	if got := str(`SELECT t.label FROM visit_items i JOIN maintenance_types t ON t.id = i.type_id WHERE t.user_id IS NOT NULL`); got != "Klimaservice" {
		t.Errorf("eigene Art: %q", got)
	}
	settings := `SELECT group_concat(x, ';') FROM (SELECT t.label || ':' || s.interval_custom || ':' || ifnull(s.interval_km,'-')
		|| ':' || ifnull(s.interval_months,'-') || ':' || s.active AS x FROM car_maintenance_settings s
		JOIN maintenance_types t ON t.id = s.type_id ORDER BY t.sort_order)`
	if got, want := str(settings), "Zündkerzen:1:30000:36:1;Glühkerzen:0:-:-:0;Klimaservice:1:-:12:1"; got != want {
		t.Errorf("Intervalle: %q", got)
	}

	// Zweiter Lauf: nichts doppelt, in v2 Gelöschtes und Geändertes bleibt so.
	for _, q := range []string{
		`DELETE FROM visits WHERE id IN (SELECT new_id FROM import_map WHERE kind = 'maintenance' AND old_id IN (1, 4))`,
		`UPDATE car_maintenance_settings SET active = 0`,
	} {
		if _, err := dst.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	rep, err = Run(ctx, dst.DB, testFiles(t), path, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.VisitsImported != 0 || count(t, dst.DB, "visits") != 2 || count(t, dst.DB, "maintenance_types") != 23 ||
		str(`SELECT SUM(active) FROM car_maintenance_settings`) != "0" {
		t.Fatalf("zweiter Lauf: %+v", rep)
	}

	// Gelöschtes Fahrzeug: auch neue v1-Wartungen werden nicht angehängt.
	if _, err := dst.Exec(`UPDATE import_map SET new_id = 0 WHERE kind = 'car'; DELETE FROM cars`); err != nil {
		t.Fatal(err)
	}
	rep, err = Run(ctx, dst.DB, testFiles(t), path, false)
	if err != nil || rep.VisitsImported != 0 || rep.VisitsSkipped != 5 || count(t, dst.DB, "visits") != 0 {
		t.Fatalf("gelöschtes Fahrzeug: %v %+v", err, rep)
	}
}

// runWith importiert die Wartungs-Fixture nach zusätzlichen v1-Änderungen.
func runWith(t *testing.T, stmts ...string) (*sql.DB, Report) {
	t.Helper()
	path := newV1WithMaintenance(t)
	src := openSQLite(t, path)
	for _, s := range stmts {
		if _, err := src.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	src.Close()
	dst := storagetest.Open(t)
	rep, err := Run(context.Background(), dst.DB, testFiles(t), path, false)
	if err != nil {
		t.Fatal(err)
	}
	return dst.DB, rep
}

func warnings(rep Report, part string) (n int) {
	for _, w := range rep.Warnings {
		if strings.Contains(w, part) {
			n++
		}
	}
	return n
}

func TestIntervalsOnlyWithIndividualFlag(t *testing.T) {
	for name, stmt := range map[string]string{
		"aus":          `UPDATE car SET useIndividualIntervals = 0`,
		"Spalte fehlt": `ALTER TABLE car DROP COLUMN useIndividualIntervals`,
	} {
		db, rep := runWith(t, stmt)
		if n := count(t, db, "car_maintenance_settings"); n != 0 || warnings(rep, "individuelle Intervalle") != 1 {
			t.Errorf("%s: %d Einstellungen, %q", name, n, rep.Warnings)
		}
	}
}

func TestIntervalsOfUnknownCarWarnOnce(t *testing.T) {
	_, rep := runWith(t, `INSERT INTO car_maintenance_intervals VALUES(4,999,1,36,30000,1),(5,999,2,36,30000,1)`)
	if warnings(rep, "Intervalle von v1-Fahrzeug 999") != 1 {
		t.Errorf("%q", rep.Warnings)
	}
}

func TestDefaultIntervalIsNotCustom(t *testing.T) {
	db, _ := runWith(t, `UPDATE car_maintenance_intervals SET time_interval = 48, mileage_interval = 60000, is_active = 0 WHERE id = 1`)
	var got string
	if err := db.QueryRow(`SELECT s.interval_custom || ':' || ifnull(s.interval_km,'-') || ':' || ifnull(s.interval_months,'-')
		|| ':' || s.active FROM car_maintenance_settings s JOIN maintenance_types t ON t.id = s.type_id
		WHERE t.label = 'Zündkerzen'`).Scan(&got); err != nil || got != "0:-:-:0" {
		t.Errorf("%q %v", got, err)
	}
}

func TestCustomTypeMatchIgnoresUmlautCase(t *testing.T) {
	db, _ := runWith(t,
		`INSERT INTO maintenance_types VALUES(4,'Ölservice',12,NULL,0,NULL),(5,'ÖLSERVICE',12,NULL,0,NULL)`,
		`INSERT INTO car_maintenance_intervals VALUES(4,10,4,6,NULL,1),(5,10,5,6,NULL,1)`)
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM maintenance_types WHERE label IN ('Ölservice', 'ÖLSERVICE')`).Scan(&n); err != nil || n != 1 {
		t.Errorf("Arten: %d %v", n, err)
	}
}
