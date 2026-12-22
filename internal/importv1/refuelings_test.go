package importv1

import (
	"context"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

// newV1WithRefuelings ergänzt newV1 um die Tabelle refueling. dateType ist der
// deklarierte Spaltentyp (v1 nutzte datetime; der Treiber liefert dann time.Time).
func newV1WithRefuelings(t *testing.T, dateType string) string {
	t.Helper()
	path := newV1(t)
	src := openSQLite(t, path)
	stmts := []string{
		`CREATE TABLE refueling (id INTEGER PRIMARY KEY, date ` + dateType + `, amount REAL, price REAL, mileage INTEGER, isPartialRefueling BOOLEAN, notes TEXT, carId INTEGER, created_at datetime, updated_at datetime)`,
		// Sommerzeit: 22:00 UTC am Vortag = 00:00 Berlin.
		`INSERT INTO refueling(id,date,amount,price,mileage,isPartialRefueling,notes,carId) VALUES(1,'2025-09-16 22:00:00.000',45.32,72.51,100000,0,' Urlaub ',10)`,
		// Winterzeit: 23:00 UTC = 00:00 Berlin des Folgetags.
		`INSERT INTO refueling(id,date,amount,price,mileage,isPartialRefueling,notes,carId) VALUES(2,'2025-12-31 23:00:00.000',20.5,31.0,100500,1,NULL,10)`,
		// Tagsüber: bleibt am selben Tag.
		`INSERT INTO refueling(id,date,amount,price,mileage,isPartialRefueling,notes,carId) VALUES(3,'2026-01-15 12:00:00.000',30,50.01,101000,0,'',10)`,
		// Fahrzeug nicht übernommen / unbekannt.
		`INSERT INTO refueling(id,date,amount,price,mileage,isPartialRefueling,notes,carId) VALUES(4,'2026-01-15 12:00:00.000',30,50,101000,0,'',999)`,
		// ungültig: Menge 0
		`INSERT INTO refueling(id,date,amount,price,mileage,isPartialRefueling,notes,carId) VALUES(5,'2026-01-16 12:00:00.000',0,50,101000,0,'',10)`,
	}
	for _, s := range stmts {
		if _, err := src.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	src.Close()
	return path
}

func TestRefuelingsImport(t *testing.T) {
	for _, dateType := range []string{"datetime", "TEXT"} {
		t.Run(dateType, func(t *testing.T) {
			dst := storagetest.Open(t)
			rep, err := Run(context.Background(), dst.DB, testFiles(t), newV1WithRefuelings(t, dateType), false)
			if err != nil {
				t.Fatal(err)
			}
			if rep.RefuelingsImported != 3 || rep.RefuelingsSkipped != 2 {
				t.Fatalf("Report: %+v", rep)
			}
			if len(rep.Warnings) < 2 {
				t.Errorf("Warnungen fehlen: %v", rep.Warnings)
			}
			type row struct {
				date    string
				liters  float64
				cents   int64
				km      float64
				partial bool
				notes   string
			}
			rows, err := dst.Query(`SELECT date, liters, price_cents, mileage_km, partial, notes FROM refuelings ORDER BY id`)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var all []row
			for rows.Next() {
				var r row
				if err := rows.Scan(&r.date, &r.liters, &r.cents, &r.km, &r.partial, &r.notes); err != nil {
					t.Fatal(err)
				}
				all = append(all, r)
			}
			if len(all) != 3 {
				t.Fatalf("Tankungen: %+v", all)
			}
			// 22:00 UTC am 16.09. (Sommerzeit, +2) = 00:00 am 17.09. in Berlin.
			if all[0].date != "2025-09-17" || all[0].liters != 45.32 || all[0].cents != 7251 || all[0].km != 100000 || all[0].partial || all[0].notes != "Urlaub" {
				t.Errorf("Tankung 1: %+v", all[0])
			}
			// 23:00 UTC am 31.12. (Winterzeit, +1) = 00:00 am 01.01.2026 in Berlin.
			if all[1].date != "2026-01-01" || !all[1].partial || all[1].cents != 3100 || all[1].notes != "" {
				t.Errorf("Tankung 2: %+v", all[1])
			}
			if all[2].date != "2026-01-15" || all[2].cents != 5001 {
				t.Errorf("Tankung 3: %+v", all[2])
			}
		})
	}
}

func TestRefuelingsImportIdempotent(t *testing.T) {
	dst := storagetest.Open(t)
	path := newV1WithRefuelings(t, "datetime")
	if _, err := Run(context.Background(), dst.DB, testFiles(t), path, false); err != nil {
		t.Fatal(err)
	}
	rep, err := Run(context.Background(), dst.DB, testFiles(t), path, false)
	if err != nil {
		t.Fatal(err)
	}
	// 3 bekannte übersprungen; 2 ungültige werden erneut gemeldet und übersprungen.
	if rep.RefuelingsImported != 0 || rep.RefuelingsSkipped != 5 {
		t.Fatalf("zweiter Lauf: %+v", rep)
	}
	if n := count(t, dst.DB, "refuelings"); n != 3 {
		t.Fatalf("Tankungen: %d", n)
	}
}

func TestRefuelingsImportDryRunAndMissingTable(t *testing.T) {
	dst := storagetest.Open(t)
	if _, err := Run(context.Background(), dst.DB, testFiles(t), newV1WithRefuelings(t, "datetime"), true); err != nil {
		t.Fatal(err)
	}
	if n := count(t, dst.DB, "refuelings"); n != 0 {
		t.Fatalf("Probelauf hat geschrieben: %d", n)
	}
	// v1-Datenbank ohne Tabelle refueling: kein Fehler.
	rep, err := Run(context.Background(), dst.DB, testFiles(t), newV1(t), false)
	if err != nil || rep.RefuelingsImported != 0 {
		t.Fatalf("ohne Tabelle: %+v %v", rep, err)
	}
}
