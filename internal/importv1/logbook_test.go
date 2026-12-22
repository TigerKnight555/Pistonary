package importv1

import (
	"context"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

func newV1WithLogbook(t *testing.T) string {
	t.Helper()
	path := newV1(t)
	src := openSQLite(t, path)
	defer src.Close()
	for _, s := range []string{
		`CREATE TABLE car_event (id INTEGER PRIMARY KEY, title TEXT, description TEXT, date date, mileage INTEGER, type varchar, cost decimal(10,2), notes TEXT, carId INTEGER)`,
		`CREATE TABLE investments (id INTEGER PRIMARY KEY, carId INTEGER, date datetime, description TEXT, amount real, category TEXT, notes TEXT)`,
		`INSERT INTO car_event VALUES
			(1,'Steinschlag','Scheibe','2025-12-31',50000,'repair',79.9,'Notiz',10),
			(2,'Komisch',NULL,'2025-05-01',NULL,'flux',NULL,NULL,10),
			(3,'Fremd',NULL,'2025-05-01',NULL,'other',NULL,NULL,999)`,
		`INSERT INTO investments VALUES
			(1,10,'2025-12-31 23:00:00.000','Stellplatz',123.45,'Parken',NULL),
			(2,10,'2025-05-01 12:00:00.000','negativ',-1,NULL,NULL)`,
	} {
		if _, err := src.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestLogbookImport(t *testing.T) {
	ctx := context.Background()
	dst := storagetest.Open(t)
	path := newV1WithLogbook(t)
	files := testFiles(t)

	count := func() (n int) {
		t.Helper()
		if err := dst.QueryRow(`SELECT (SELECT COUNT(*) FROM events) + (SELECT COUNT(*) FROM expenses)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	rep, err := Run(ctx, dst.DB, files, path, true)
	if err != nil || rep.EventsImported != 2 || rep.ExpensesImported != 1 || count() != 0 {
		t.Fatalf("Probelauf: %+v %v", rep, err)
	}
	rep, err = Run(ctx, dst.DB, files, path, false)
	if err != nil || rep.EventsImported != 2 || rep.EventsSkipped != 1 || rep.ExpensesImported != 1 || rep.ExpensesSkipped != 1 {
		t.Fatalf("Import: %+v %v", rep, err)
	}
	str := func(query string) string {
		t.Helper()
		var s string
		if err := dst.QueryRow(query).Scan(&s); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return s
	}
	event := `SELECT date || '|' || type || '|' || title || '|' || description || '|' || notes || '|' || ifnull(mileage_km,'-')
		|| '|' || ifnull(cost_cents,'-') FROM events ORDER BY id LIMIT 1 OFFSET `
	for offset, want := range map[string]string{
		"0": "2025-12-31|repair|Steinschlag|Scheibe|Notiz|50000.0|7990", // reines Datum: nicht verschoben
		"1": "2025-05-01|other|Komisch|||-|-",
	} {
		if got := str(event + offset); got != want {
			t.Errorf("Ereignis: %q, erwartet %q", got, want)
		}
	}
	if got, want := str(`SELECT date || '|' || description || '|' || category || '|' || amount_cents FROM expenses`),
		"2026-01-01|Stellplatz|Parken|12345"; got != want {
		t.Errorf("Ausgabe: %q", got)
	}

	// Zweiter Lauf: nichts doppelt, in v2 Gelöschtes bleibt gelöscht.
	if _, err := dst.Exec(`DELETE FROM expenses`); err != nil {
		t.Fatal(err)
	}
	rep, err = Run(ctx, dst.DB, files, path, false)
	if err != nil || rep.EventsImported != 0 || rep.ExpensesImported != 0 || count() != 2 {
		t.Fatalf("zweiter Lauf: %+v %v", rep, err)
	}
}
