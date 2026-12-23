package backup

import (
	"context"
	"path/filepath"
	"testing"
)

// Belege und Typenschild-Fotos gehören in jede Sicherung und deren Zähler.
func TestBackupCoversAttachments(t *testing.T) {
	e := newEnv(t, "Alt", imgA)
	e.exec(`INSERT INTO visits(id, car_id, date) VALUES(1, 1, '2026-04-01')`)
	names := map[string]string{
		"invoice": "11111111111111111111111111111111.jpg",
		"photo":   "22222222222222222222222222222222.jpg",
		"plate":   "33333333333333333333333333333333.jpg",
	}
	for kind, name := range names {
		var visit any = 1
		if kind == "plate" {
			visit = nil
		}
		e.exec(`INSERT INTO attachments(car_id, visit_id, kind, file_name, content_type, size_bytes)
			VALUES(1, ?, ?, ?, 'image/jpeg', 4)`, visit, kind, name)
		e.write("uploads/"+name, kind)
	}
	path := e.run()
	files := readZip(t, path)
	for kind, name := range names {
		if string(files[uploadsPrefix+name]) != kind {
			t.Errorf("%s fehlt: %v", kind, files)
		}
	}
	dir := t.TempDir()
	p, err := unpack(context.Background(), path, dir, noLimits, true)
	if err != nil || p.Counts.Images != 4 || p.Missing != 0 {
		t.Fatalf("Vorschau: %+v %v", p, err)
	}
	for _, name := range names {
		if !exists(filepath.Join(dir, uploadsDir, name)) {
			t.Errorf("nicht entpackt: %s", name)
		}
	}
}
