package importv1

import (
	"context"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

func TestImportsCarInfoOnceIntoEmptyFields(t *testing.T) {
	ctx := context.Background()
	path := newV1(t)
	dst := storagetest.Open(t)
	files := testFiles(t)
	run := func() Report {
		t.Helper()
		rep, err := Run(ctx, dst.DB, files, path, false)
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	run() // ohne additionalInfo übernommen
	exec := func(q string, args ...any) {
		t.Helper()
		src := openSQLite(t, path)
		defer src.Close()
		if _, err := src.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE car SET additionalInfo = '{"vin":" wvw zzz1jz3w386752 ","color":"Rot"}' WHERE id = 10`)
	exec(`UPDATE car SET additionalInfo = '{"vin":5,"color":["x"]}' WHERE id = 11`)
	exec(`UPDATE car SET additionalInfo = 'kaputt{' WHERE id = 12`)
	if _, err := dst.Exec(`UPDATE cars SET color_name = 'Blau' WHERE model = 'Golf'`); err != nil {
		t.Fatal(err)
	}
	if rep := run(); rep.CarInfoImported != 1 {
		t.Fatalf("ergänzt: %+v", rep)
	}
	var vin, color string
	read := func() {
		t.Helper()
		if err := dst.QueryRow(`SELECT vin, color_name FROM cars WHERE model = 'Golf'`).Scan(&vin, &color); err != nil {
			t.Fatal(err)
		}
	}
	if read(); vin != "WVWZZZ1JZ3W386752" || color != "Blau" {
		t.Fatalf("vin %q, Farbe %q", vin, color)
	}
	if _, err := dst.Exec(`UPDATE cars SET vin = '' WHERE model = 'Golf'`); err != nil {
		t.Fatal(err)
	}
	run()
	if read(); vin != "" {
		t.Fatalf("in v2 geleerte FIN kam zurück: %q", vin)
	}
}
