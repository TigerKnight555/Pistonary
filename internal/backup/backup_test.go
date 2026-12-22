package backup

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/TigerKnight555/Pistonary/internal/storage"
)

const (
	imgA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.jpg"
	imgB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.jpg"
)

type env struct {
	t   *testing.T
	dir string
	db  *storage.DB
	s   *Service
}

// newEnv legt einen Stand an, der an name und image erkennbar ist.
func newEnv(t *testing.T, name, image string) *env {
	t.Helper()
	dir := t.TempDir()
	db, err := storage.Open(filepath.Join(dir, dbName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	e := &env{t: t, dir: dir, db: db, s: New(context.Background(), db.DB, dir, "", "v2.6.0")}
	e.exec(`INSERT INTO users(id, name, email, password_hash, is_admin) VALUES(1, ?, 'a@example.org', 'hash', 1)`, name)
	e.exec(`INSERT INTO sessions(token_hash, user_id, expires_at) VALUES('geheime-sitzung', 1, 9999999999)`)
	e.exec(`INSERT INTO cars(id, owner_id, manufacturer, model) VALUES(1, 1, 'Toyota', ?)`, name)
	if image != "" {
		e.exec(`INSERT INTO attachments(car_id, kind, file_name, content_type, size_bytes) VALUES(1, 'car_image', ?, 'image/jpeg', 4)`, image)
		e.write(filepath.Join("uploads", image), "bild-"+name)
	}
	return e
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.db.Exec(q, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) write(rel, content string) {
	e.t.Helper()
	path := filepath.Join(e.dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) run() string {
	e.t.Helper()
	if err := e.s.Run(context.Background()); err != nil {
		e.t.Fatal(err)
	}
	st := e.status()
	return filepath.Join(e.s.Dir(), st.File)
}

func (e *env) status() Status {
	e.t.Helper()
	st, err := e.s.Status(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	return st
}

func readZip(t *testing.T, path string) map[string][]byte {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	out := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name], err = io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestCreate(t *testing.T) {
	e := newEnv(t, "Alt", imgA)
	e.exec(`INSERT INTO cars(id, owner_id, manufacturer, model) VALUES(2, 1, 'VW', 'Golf')`)
	e.exec(`INSERT INTO attachments(car_id, kind, file_name, content_type, size_bytes) VALUES(2, 'car_image', ?, 'image/jpeg', 4)`, imgB)
	e.write("uploads/cccccccccccccccccccccccccccccccc.jpg", "verwaist")
	path := e.run()

	files := readZip(t, path)
	if len(files) != 3 || string(files[uploadsPrefix+imgA]) != "bild-Alt" {
		t.Fatalf("Inhalt: %v", files)
	}
	z, _ := zip.OpenReader(path)
	defer z.Close()
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, uploadsPrefix) && f.Method != zip.Store {
			t.Errorf("Bild komprimiert: %s", f.Name)
		}
	}
	m, err := readManifest(z.File[len(z.File)-1], uiLimits)
	if err != nil {
		t.Fatal(err)
	}
	if m.Format != 1 || m.AppVersion != "v2.6.0" || m.Schema != storage.LatestVersion() ||
		m.Counts != (Counts{Users: 1, Cars: 2, Images: 1}) || !slices.Equal(m.MissingImages, []string{imgB}) {
		t.Fatalf("Manifest: %+v", m)
	}
	if strings.Contains(string(files[dbName]), "geheime-sitzung") {
		t.Error("Sitzung steckt in der Sicherung")
	}
	var sessions int
	e.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions)
	if sessions != 1 {
		t.Errorf("laufende Sitzungen: %d", sessions)
	}
	st := e.status()
	if st.LastSuccess == nil || st.Error != "" || !strings.Contains(st.Warning, "1 Bild") || len(st.Files) != 1 || st.Size == 0 {
		t.Fatalf("Status: %+v", st)
	}
	if names := dirNames(t, e.s.Dir()); len(names) != 1 {
		t.Errorf("Reste im Ordner: %v", names)
	}
}

func TestVerifyDetectsDamage(t *testing.T) {
	e := newEnv(t, "Alt", imgA)
	path := e.run()
	z, _ := zip.OpenReader(path)
	m, _ := readManifest(z.File[len(z.File)-1], uiLimits)
	z.Close()
	if err := verifyZip(context.Background(), path, m); err != nil {
		t.Fatal(err)
	}
	m.Files[1].SHA256 = strings.Repeat("0", 64)
	if err := verifyZip(context.Background(), path, m); err == nil {
		t.Fatal("falsche Prüfsumme nicht erkannt")
	}
}

func TestOnlyOneAtATime(t *testing.T) {
	e := newEnv(t, "Alt", "")
	unlock, err := e.s.lock()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.Run(context.Background()); err != ErrBusy {
		t.Fatalf("Run: %v", err)
	}
	unlock()
	e.run()
}

func TestNotEnoughSpace(t *testing.T) {
	e := newEnv(t, "Alt", imgA)
	freeSpace = func(string) (uint64, bool) { return 10, true }
	defer func() { freeSpace = diskFree }()
	if err := e.s.Run(context.Background()); err == nil {
		t.Fatal("kein Fehler")
	}
	st := e.status()
	if !strings.Contains(st.Error, errNoSpace) || st.LastSuccess != nil || st.Failures != 1 || len(st.Files) != 0 {
		t.Fatalf("Status: %+v", st)
	}
}

func TestDiskFree(t *testing.T) {
	if free, ok := diskFree(t.TempDir()); ok && free == 0 {
		t.Fatal("0 Bytes frei")
	}
}

func TestErrorsHideServerPaths(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.write("backups", "Datei statt Ordner")
	if err := e.s.Run(context.Background()); err == nil {
		t.Fatal("kein Fehler")
	}
	st, _ := e.s.store.all(context.Background())
	if strings.Contains(st[keyResult], filepath.Base(e.dir)) {
		t.Errorf("Pfad im Status: %s", st[keyResult])
	}
}

func TestRetention(t *testing.T) {
	e := newEnv(t, "Alt", "")
	var keep, own []string
	for i := range 8 {
		day := time.Date(2026, 1, 1+i, 2, 30, 0, 0, time.UTC).Format(stampLayout)
		for _, name := range []string{
			"pistonary-" + day + ".zip",
			"pre-restore-" + day + ".zip",
			"pre-update-v2.0.0-v2.1.0-" + day + ".db",
			"pre-import-v1-" + day + ".123.db",
		} {
			e.write("backups/"+name, "x")
			if strings.HasPrefix(name, "pistonary") {
				own = append(own, name)
			}
			// pre-restore-* räumt nur eine gelungene Wiederherstellung auf.
			if (strings.HasPrefix(name, "pistonary") && i >= 6) || (strings.HasPrefix(name, "pre-restore") || !strings.HasPrefix(name, "pistonary") && i >= 3) {
				keep = append(keep, name)
			}
		}
	}
	foreign := []string{"pistonary-20200101-000000.zip.bak", "pistonary-alt.zip", "notizen.txt", "pre-update-x.db"}
	for _, name := range foreign {
		e.write("backups/"+name, "x")
	}
	// Eine fremde Sicherung (nicht von dieser Installation) bleibt immer liegen.
	foreign = append(foreign, "pistonary-20250101-000000.zip")
	e.write("backups/pistonary-20250101-000000.zip", "x")
	if err := e.s.store.saveResult(context.Background(), Result{Own: own}); err != nil {
		t.Fatal(err)
	}
	if err := e.s.SaveSettings(context.Background(), Settings{Enabled: true, Time: "02:30", Keep: 3}); err != nil {
		t.Fatal(err)
	}
	newest := filepath.Base(e.run())
	want := append(append(keep, foreign...), newest)
	got := dirNames(t, e.s.Dir())
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("\ngot  %v\nwant %v", got, want)
	}
}

func TestSecondTarget(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.s.SecondDir = t.TempDir()
	path := e.run()
	if names := dirNames(t, e.s.SecondDir); len(names) != 1 || names[0] != filepath.Base(path) {
		t.Fatalf("zweites Ziel: %v", names)
	}
	e.s.SecondDir = filepath.Join(t.TempDir(), "nicht-eingehaengt")
	e.run()
	st := e.status()
	if st.SecondError == "" || st.Error != "" || st.LastSuccess == nil || len(st.Files) != 2 || !st.SecondTarget {
		t.Fatalf("Status: %+v", st)
	}
	if strings.Contains(st.SecondError, "nicht-eingehaengt") {
		t.Error("Serverpfad im Fehler")
	}
	if exists(e.s.SecondDir) {
		t.Error("zweites Ziel wurde angelegt")
	}
}

func TestSettings(t *testing.T) {
	e := newEnv(t, "Alt", "")
	if st := e.status(); st.Settings != (Settings{Enabled: true, Time: "02:30", Keep: 14}) {
		t.Fatalf("Standard: %+v", st.Settings)
	}
	for _, bad := range []Settings{{Time: "2:30", Keep: 1}, {Time: "24:00", Keep: 1}, {Time: "02:30", Keep: 0}, {Time: "02:30", Keep: 366}} {
		if e.s.SaveSettings(context.Background(), bad) == nil {
			t.Errorf("angenommen: %+v", bad)
		}
	}
	want := Settings{Enabled: false, Time: "23:05", Keep: 365}
	if err := e.s.SaveSettings(context.Background(), want); err != nil {
		t.Fatal(err)
	}
	if st := e.status(); st.Settings != want || st.NextRun != nil {
		t.Fatalf("gespeichert: %+v", st)
	}
}

func TestDeleteOnlyStrictNames(t *testing.T) {
	e := newEnv(t, "Alt", "")
	path := e.run()
	for _, name := range []string{"../pistonary.db", "pistonary.db", "pistonary-20000101-000000.zip", ""} {
		if e.s.Delete(name) == nil {
			t.Errorf("%q gelöscht", name)
		}
	}
	if err := e.s.Delete(filepath.Base(path)); err != nil || exists(path) {
		t.Fatalf("löschen: %v", err)
	}
}
