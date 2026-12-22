package importv1

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/storage"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

func testFiles(t *testing.T) uploads.Dir { return uploads.In(t.TempDir()) }

func dataURL(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 2000, 1000))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

// newV1WithImages: Fahrzeug 10 hat ein gültiges Bild, 11 ein WebP, 12 Unsinn.
func newV1WithImages(t *testing.T) string {
	t.Helper()
	path := newV1(t)
	src := openSQLite(t, path)
	defer src.Close()
	webp := "data:image/webp;base64," + base64.StdEncoding.EncodeToString([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "))
	for id, img := range map[int]string{10: dataURL(t), 11: webp, 12: "data:image/jpeg;base64,%%%"} {
		if _, err := src.Exec(`UPDATE car SET image = ? WHERE id = ?`, img, id); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func fileCount(t *testing.T, d uploads.Dir) int {
	t.Helper()
	e, err := os.ReadDir(string(d))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return len(e)
}

func run(t *testing.T, dst *storage.DB, files uploads.Dir, path string, dry bool) Report {
	t.Helper()
	rep, err := Run(context.Background(), dst.DB, files, path, dry)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func carOf(t *testing.T, dst *storage.DB, oldID int) (id, owner int64) {
	t.Helper()
	err := dst.QueryRow(`SELECT c.id, c.owner_id FROM import_map m JOIN cars c ON c.id = m.new_id
		WHERE m.kind = 'car' AND m.old_id = ?`, oldID).Scan(&id, &owner)
	if err != nil {
		t.Fatal(err)
	}
	return
}

func TestImportImages(t *testing.T) {
	dst, files, path := storagetest.Open(t), testFiles(t), newV1WithImages(t)

	rep := run(t, dst, files, path, true)
	if rep.ImagesImported != 1 || rep.ImagesSkipped != 2 || fileCount(t, files) != 0 || count(t, dst.DB, "attachments") != 0 {
		t.Fatalf("Probelauf: %+v, %d Dateien", rep, fileCount(t, files))
	}

	rep = run(t, dst, files, path, false)
	if rep.ImagesImported != 1 || rep.ImagesSkipped != 2 || len(warningsWith(rep, "Fahrzeugbild")) != 2 {
		t.Fatalf("Import: %+v", rep)
	}
	id, owner := carOf(t, dst, 10)
	c, err := cars.NewStore(dst.DB).Get(context.Background(), owner, id)
	if err != nil || c.ImageID == nil {
		t.Fatalf("imageId fehlt: %+v %v", c, err)
	}
	var name string
	var size int64
	dst.QueryRow(`SELECT file_name, size_bytes FROM attachments WHERE car_id = ?`, id).Scan(&name, &size)
	p, _ := files.Path(name)
	info, err := os.Stat(p)
	if err != nil || info.Size() != size || fileCount(t, files) != 1 {
		t.Fatalf("Datei: %v %d", err, fileCount(t, files))
	}

	rep = run(t, dst, files, path, false)
	if rep.ImagesImported != 0 || fileCount(t, files) != 1 || count(t, dst.DB, "attachments") != 1 {
		t.Fatalf("zweiter Lauf: %+v", rep)
	}

	// In v2 gelöscht: bleibt gelöscht.
	store := cars.NewStore(dst.DB)
	store.Files = files
	if err := store.DeleteImage(context.Background(), owner, id); err != nil {
		t.Fatal(err)
	}
	rep = run(t, dst, files, path, false)
	if rep.ImagesImported != 0 || fileCount(t, files) != 0 || count(t, dst.DB, "attachments") != 0 {
		t.Fatalf("nach Löschen: %+v", rep)
	}
}

// Fahrzeuge aus einem früheren Lauf ohne Bildimport bekommen das Bild nach,
// ein in v2 gesetztes Bild bleibt.
func TestImportImagesForExistingCars(t *testing.T) {
	for _, userSet := range []bool{false, true} {
		dst, files, path := storagetest.Open(t), testFiles(t), newV1(t)
		run(t, dst, files, path, false)
		id, owner := carOf(t, dst, 10)
		store := cars.NewStore(dst.DB)
		store.Files = files
		if userSet {
			if _, err := store.SetImage(context.Background(), owner, id, []byte("eigenes")); err != nil {
				t.Fatal(err)
			}
		}
		src := openSQLite(t, path)
		if _, err := src.Exec(`UPDATE car SET image = ? WHERE id = 10`, dataURL(t)); err != nil {
			t.Fatal(err)
		}
		src.Close()
		rep := run(t, dst, files, path, false)
		want := 1
		if userSet {
			want = 0
		}
		if rep.ImagesImported != want || fileCount(t, files) != 1 || count(t, dst.DB, "attachments") != 1 {
			t.Fatalf("userSet=%v: %+v, %d Dateien", userSet, rep, fileCount(t, files))
		}
		if userSet {
			if err := store.DeleteImage(context.Background(), owner, id); err != nil {
				t.Fatal(err)
			}
			if rep := run(t, dst, files, path, false); rep.ImagesImported != 0 {
				t.Fatalf("gelöschtes eigenes Bild: v1-Bild kam zurück: %+v", rep)
			}
		}
	}
}

func TestImportFailureLeavesNoFiles(t *testing.T) {
	dst, files, path := storagetest.Open(t), testFiles(t), newV1WithImages(t)
	if _, err := dst.Exec(`CREATE TRIGGER boom BEFORE INSERT ON attachments BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), dst.DB, files, path, false); err == nil {
		t.Fatal("Fehler erwartet")
	}
	if fileCount(t, files) != 0 || count(t, dst.DB, "cars") != 0 {
		t.Fatalf("Reste: %d Dateien, %d Fahrzeuge", fileCount(t, files), count(t, dst.DB, "cars"))
	}
}
