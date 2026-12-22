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
}
