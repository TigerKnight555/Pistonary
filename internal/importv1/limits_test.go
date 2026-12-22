package importv1

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLogbookImportTruncatesAndReadsFloatMileage(t *testing.T) {
	long := func(n int) string { return strings.Repeat("ä", n) }
	dst, rep := runWith(t,
		`CREATE TABLE car_event (id INTEGER PRIMARY KEY, title TEXT, description TEXT, date date, mileage INTEGER, type varchar, cost decimal(10,2), notes TEXT, carId INTEGER)`,
		`CREATE TABLE investments (id INTEGER PRIMARY KEY, carId INTEGER, date datetime, description TEXT, amount real, category TEXT, notes TEXT)`,
		fmt.Sprintf(`INSERT INTO car_event VALUES(1,'%s','%s','2025-05-01',50000.5,'repair',1,'%s',10)`, long(201), long(2001), long(2001)),
		fmt.Sprintf(`INSERT INTO investments VALUES(1,10,'2025-05-01 12:00:00.000','%s',1,'%s','%s')`, long(201), long(101), long(2001)),
		`INSERT INTO car_event VALUES(2,'alt',NULL,'1899-12-31',1,'other',NULL,NULL,10)`,
		`INSERT INTO car_event VALUES(3,'fern',NULL,'9999-01-01',1,'other',NULL,NULL,10)`,
		`INSERT INTO investments VALUES(2,10,'0202-05-01 12:00:00.000','alt',1,NULL,NULL)`,
	)
	if rep.EventsImported != 1 || rep.EventsSkipped != 2 || rep.ExpensesImported != 1 || rep.ExpensesSkipped != 1 {
		t.Fatalf("Report: %+v", rep)
	}
	var title, desc, notes string
	var km float64
	if err := dst.QueryRow(`SELECT title, description, notes, mileage_km FROM events`).Scan(&title, &desc, &notes, &km); err != nil {
		t.Fatal(err)
	}
	n := utf8.RuneCountInString
	if n(title) != 200 || n(desc) != 2000 || n(notes) != 2000 || km != 50000.5 {
		t.Errorf("Ereignis: %d %d %d %v", n(title), n(desc), n(notes), km)
	}
	var category string
	if err := dst.QueryRow(`SELECT description, category, notes FROM expenses`).Scan(&desc, &category, &notes); err != nil {
		t.Fatal(err)
	}
	if n(desc) != 200 || n(category) != 100 || n(notes) != 2000 {
		t.Errorf("Ausgabe: %d %d %d", n(desc), n(category), n(notes))
	}
	if got := warnings(rep, "gekürzt"); got != 6 {
		t.Errorf("Kürzungswarnungen: %d %v", got, rep.Warnings)
	}
}

func TestImportToleratesFractionalIntegers(t *testing.T) {
	dst, rep := runWith(t,
		`UPDATE car SET mileage = 1234.5, year = 2001.0, power = 85.4, engineSize = 1998.6 WHERE id = 10`,
		`CREATE TABLE refueling (id INTEGER PRIMARY KEY, date datetime, amount REAL, price REAL, mileage INTEGER, isPartialRefueling BOOLEAN, notes TEXT, carId INTEGER)`,
		`INSERT INTO refueling VALUES(1,'2025-05-01 12:00:00.000',10,20,1000.5,0,NULL,10)`,
		`INSERT INTO refueling VALUES(2,'9999-05-01 12:00:00.000',10,20,1200,0,NULL,10)`,
		`DELETE FROM maintenance`,
		`INSERT INTO maintenance(id,carId,lastMileage,type,lastPerformed) VALUES(1,10,1100.5,'other','2025-05-01 12:00:00.000')`,
		`INSERT INTO maintenance(id,carId,lastMileage,type,lastPerformed) VALUES(2,10,1100,'other','1899-05-01 12:00:00.000')`,
		`UPDATE car_maintenance_intervals SET time_interval = 36.0, mileage_interval = 30000.4`,
	)
	if rep.RefuelingsImported != 1 || rep.RefuelingsSkipped != 1 || rep.VisitsImported != 1 || rep.VisitsSkipped != 1 {
		t.Fatalf("Report: %+v", rep)
	}
	var got string
	if err := dst.QueryRow(`SELECT (SELECT mileage_km || '|' || year || '|' || power_ps || '|' || engine_ccm FROM cars WHERE mileage_km = 1234.5)
		|| '|' || (SELECT mileage_km FROM refuelings) || '|' || (SELECT mileage_km FROM visits)`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := "1234.5|2001|85|1999|1000.5|1100.5"; got != want {
		t.Errorf("%q, erwartet %q", got, want)
	}
}
