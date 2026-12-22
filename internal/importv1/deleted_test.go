package importv1

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/storage"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

// importedCar führt den ersten Import aus und liefert Fahrzeug-ID und Besitzer von v1-Fahrzeug 10.
func importedCar(t *testing.T) (dst *storage.DB, path string, carID, owner int64) {
	t.Helper()
	dst = storagetest.Open(t)
	path = newV1WithRefuelings(t, "datetime")
	if _, err := Run(context.Background(), dst.DB, testFiles(t), path, false); err != nil {
		t.Fatal(err)
	}
	err := dst.QueryRow(`SELECT c.id, c.owner_id FROM import_map m JOIN cars c ON c.id = m.new_id
		WHERE m.kind = 'car' AND m.old_id = 10`).Scan(&carID, &owner)
	if err != nil {
		t.Fatal(err)
	}
	return
}

func addV1Refueling(t *testing.T, path string) {
	t.Helper()
	src := openSQLite(t, path)
	defer src.Close()
	if _, err := src.Exec(`INSERT INTO refueling(id,date,amount,price,mileage,isPartialRefueling,notes,carId)
		VALUES(6,'2026-02-01 12:00:00.000',30,50,102000,0,'',10)`); err != nil {
		t.Fatal(err)
	}
}

func warningsWith(rep Report, part string) []string {
	return slices.DeleteFunc(slices.Clone(rep.Warnings), func(w string) bool { return !strings.Contains(w, part) })
}

func TestReimportAfterCarDeleted(t *testing.T) {
	ctx := context.Background()
	dst, path, carID, owner := importedCar(t)
	if err := cars.NewStore(dst.DB).Delete(ctx, owner, carID); err != nil {
		t.Fatal(err)
	}
	var newID int64 = -1
	if err := dst.QueryRow(`SELECT new_id FROM import_map WHERE kind = 'car' AND old_id = 10`).Scan(&newID); err != nil || newID != 0 {
		t.Fatalf("new_id = %d, %v", newID, err)
	}
	before := count(t, dst.DB, "cars")
	addV1Refueling(t, path)
	rep, err := Run(ctx, dst.DB, testFiles(t), path, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.CarsImported != 0 || rep.RefuelingsImported != 0 || count(t, dst.DB, "cars") != before || count(t, dst.DB, "refuelings") != 0 {
		t.Fatalf("Report: %+v", rep)
	}
	if w := warningsWith(rep, "gelöscht"); len(w) != 1 {
		t.Fatalf("genau eine Warnung erwartet: %v", rep.Warnings)
	}
}

func TestReimportReusedCarIDOfOtherUser(t *testing.T) {
	ctx := context.Background()
	dst, path, carID, owner := importedCar(t)
	// Verwaiste Zuordnung wie vor der Korrektur: Löschen ohne import_map-Pflege.
	if _, err := dst.Exec(`DELETE FROM cars WHERE id = ?`, carID); err != nil {
		t.Fatal(err)
	}
	addV1Refueling(t, path)
	rep, err := Run(ctx, dst.DB, testFiles(t), path, false)
	if err != nil || rep.RefuelingsImported != 0 {
		t.Fatalf("fehlendes Fahrzeug: %+v %v", rep, err)
	}
	res, err := dst.Exec(`INSERT INTO users(name, email, password_hash, is_admin) VALUES('x', 'x@example.org', 'h', 0)`)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := res.LastInsertId()
	if other == owner {
		t.Fatal("Testaufbau: gleicher Besitzer")
	}
	if _, err := dst.Exec(`INSERT INTO cars(id, owner_id, manufacturer, model) VALUES(?, ?, 'VW', 'Golf')`, carID, other); err != nil {
		t.Fatal(err)
	}
	rep, err = Run(ctx, dst.DB, testFiles(t), path, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.RefuelingsImported != 0 || count(t, dst.DB, "refuelings") != 0 || len(warningsWith(rep, "nicht zum")) != 1 {
		t.Fatalf("Report: %+v", rep)
	}
}
