package importv1

import (
	"context"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/prefs"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

func TestImportsSelectedCar(t *testing.T) {
	ctx := context.Background()
	v1 := newV1(t)
	src := openSQLite(t, v1)
	if _, err := src.Exec(`UPDATE users SET selectedCarId = (SELECT MAX(id) FROM car c WHERE c.userId = users.id)`); err != nil {
		t.Fatal(err)
	}
	dst := storagetest.Open(t)
	for range 2 { // idempotent
		if _, err := Run(ctx, dst.DB, uploads.In(t.TempDir()), v1, false); err != nil {
			t.Fatal(err)
		}
	}
	var user, car int64
	if err := dst.QueryRow(`SELECT owner_id, MAX(id) FROM cars GROUP BY owner_id LIMIT 1`).Scan(&user, &car); err != nil {
		t.Fatal(err)
	}
	set, err := prefs.Load(ctx, dst.DB, user)
	if err != nil || set.SelectedCarID == nil || *set.SelectedCarID != car {
		t.Fatalf("gewähltes Fahrzeug: %+v %v (erwartet %d)", set.SelectedCarID, err, car)
	}
}
