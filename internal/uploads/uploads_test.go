package uploads

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

func TestWrite(t *testing.T) {
	d := In(t.TempDir())
	name, err := d.Write([]byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	path, err := d.Path(name)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		dir, _ := os.Stat(string(d))
		if info.Mode().Perm() != 0o600 || dir.Mode().Perm() != 0o700 {
			t.Errorf("Rechte: %v %v", info.Mode(), dir.Mode())
		}
	}
	if _, err := d.Path("../pistonary.db"); err == nil {
		t.Error("fremder Pfad angenommen")
	}
}

func TestSweepRemovesOnlyOldOrphans(t *testing.T) {
	db := storagetest.Open(t)
	d := In(t.TempDir())
	if n, err := d.Sweep(context.Background(), db.DB, time.Hour); n != 0 || err != nil {
		t.Fatalf("ohne Ordner: %d %v", n, err)
	}
	kept, _ := d.Write([]byte("x"))
	orphan, _ := d.Write([]byte("x"))
	young, _ := d.Write([]byte("x"))
	tmp := strings.Repeat("a", 32) + ".jpg.tmp"
	foreign := "urlaub.jpg"
	for _, n := range []string{tmp, foreign} {
		os.WriteFile(filepath.Join(string(d), n), []byte("x"), 0o600)
	}
	old := time.Now().Add(-2 * time.Hour)
	for _, n := range []string{kept, orphan, tmp, foreign} {
		os.Chtimes(filepath.Join(string(d), n), old, old)
	}
	for _, q := range []string{
		`INSERT INTO users(id, name, email, password_hash) VALUES(1, 'a', 'a@example.org', 'h')`,
		`INSERT INTO cars(id, owner_id, manufacturer, model) VALUES(1, 1, 'VW', 'Golf')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO attachments(car_id, kind, file_name, content_type, size_bytes)
		VALUES(1, 'car_image', ?, 'image/jpeg', 1)`, kept); err != nil {
		t.Fatal(err)
	}
	n, err := d.Sweep(context.Background(), db.DB, time.Hour)
	if err != nil || n != 2 {
		t.Fatalf("Sweep: %d %v", n, err)
	}
	for name, want := range map[string]bool{kept: true, young: true, foreign: true, orphan: false, tmp: false} {
		_, err := os.Stat(filepath.Join(string(d), name))
		if (err == nil) != want {
			t.Errorf("%s vorhanden=%v, erwartet %v", name, err == nil, want)
		}
	}
	// Verwaiste Dateien sind nur verschoben, mit frischem Zeitstempel.
	for _, name := range []string{orphan, tmp} {
		info, err := os.Stat(filepath.Join(string(d), ".trash", name))
		if err != nil || time.Since(info.ModTime()) > time.Hour {
			t.Errorf("%s nicht im Papierkorb: %v", name, err)
		}
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(filepath.Join(string(d), ".trash")); info.Mode().Perm() != 0o700 {
			t.Errorf("Rechte: %v", info.Mode())
		}
	}
}

func TestSweepEmptiesTrashAfter90Days(t *testing.T) {
	db := storagetest.Open(t)
	d := In(t.TempDir())
	trash := filepath.Join(string(d), ".trash")
	os.MkdirAll(trash, 0o700)
	fresh, stale := strings.Repeat("a", 32)+".jpg", strings.Repeat("b", 32)+".jpg"
	for name, age := range map[string]int{fresh: 89, stale: 91, "urlaub.jpg": 91} {
		path := filepath.Join(trash, name)
		os.WriteFile(path, []byte("x"), 0o600)
		at := time.Now().AddDate(0, 0, -age)
		os.Chtimes(path, at, at)
	}
	if _, err := d.Sweep(context.Background(), db.DB, time.Hour); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{fresh: true, stale: false, "urlaub.jpg": true} {
		if _, err := os.Stat(filepath.Join(trash, name)); (err == nil) != want {
			t.Errorf("%s vorhanden=%v, erwartet %v", name, err == nil, want)
		}
	}
}

// Wird eine ältere Datenbank zurückgespielt und später wieder die neuere, kommen
// die zwischenzeitlich verschobenen Bilder zurück.
func TestSweepRestoresReferencedFiles(t *testing.T) {
	db := storagetest.Open(t)
	d := In(t.TempDir())
	name, err := d.Write([]byte("bild"))
	if err != nil {
		t.Fatal(err)
	}
	path, _ := d.Path(name)
	old := time.Now().AddDate(0, 0, -200)
	os.Chtimes(path, old, old)
	if n, err := d.Sweep(context.Background(), db.DB, time.Hour); n != 1 || err != nil {
		t.Fatalf("verschieben: %d %v", n, err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("Datei liegt noch im Upload-Ordner")
	}
	for _, q := range []string{
		`INSERT INTO users(id, name, email, password_hash) VALUES(1, 'a', 'a@example.org', 'h')`,
		`INSERT INTO cars(id, owner_id, manufacturer, model) VALUES(1, 1, 'VW', 'Golf')`,
		`INSERT INTO attachments(car_id, kind, file_name, content_type, size_bytes) VALUES(1, 'car_image', '` + name + `', 'image/jpeg', 4)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// Auch nach Ablauf der Frist wird erst zurückgeholt, dann geleert.
	os.Chtimes(filepath.Join(string(d), ".trash", name), old, old)
	if _, err := d.Sweep(context.Background(), db.DB, time.Hour); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "bild" {
		t.Fatalf("nicht wiederhergestellt: %q %v", data, err)
	}
}

// Belege ohne Termin (ältere Version hat einen Termin gelöscht) verschwinden.
func TestSweepDropsReceiptsWithoutVisit(t *testing.T) {
	db := storagetest.Open(t)
	d := In(t.TempDir())
	receipt, _ := d.Write([]byte("x"))
	plate, _ := d.Write([]byte("x"))
	for _, q := range []string{
		`INSERT INTO users(id, name, email, password_hash) VALUES(1, 'a', 'a@example.org', 'h')`,
		`INSERT INTO cars(id, owner_id, manufacturer, model) VALUES(1, 1, 'VW', 'Golf')`,
		`INSERT INTO attachments(car_id, kind, file_name, content_type, size_bytes) VALUES(1, 'invoice', '` + receipt + `', 'image/jpeg', 1)`,
		`INSERT INTO attachments(car_id, kind, file_name, content_type, size_bytes) VALUES(1, 'plate', '` + plate + `', 'image/jpeg', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	n, err := d.Sweep(context.Background(), db.DB, 0)
	var rows int
	db.QueryRow(`SELECT COUNT(*) FROM attachments`).Scan(&rows)
	if err != nil || n != 1 || rows != 1 {
		t.Fatalf("%d Dateien, %d Zeilen, %v", n, rows, err)
	}
}
