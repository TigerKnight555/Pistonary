package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/storage"
)

// writeTestZip schreibt Einträge ohne jede Prüfung.
func writeTestZip(t *testing.T, names []string, contents map[string][]byte, mode fs.FileMode) string {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range names {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if mode != 0 && name != dbName && name != manifestName {
			h.SetMode(mode)
		}
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(contents[name])
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test.zip")
	os.WriteFile(path, buf.Bytes(), 0o600)
	return path
}

// rebuild ändert eine echte Sicherung und rechnet das Manifest passend nach.
func rebuild(t *testing.T, path string, change func(files map[string][]byte, m *Manifest)) string {
	t.Helper()
	files := readZip(t, path)
	var m Manifest
	if err := json.Unmarshal(files[manifestName], &m); err != nil {
		t.Fatal(err)
	}
	delete(files, manifestName)
	change(files, &m)
	names := slices.Sorted(maps.Keys(files))
	m.Files = nil
	for _, name := range names {
		sum := sha256.Sum256(files[name])
		m.Files = append(m.Files, File{Name: name, Size: int64(len(files[name])), SHA256: hex.EncodeToString(sum[:])})
	}
	files[manifestName], _ = json.Marshal(m)
	return writeTestZip(t, append(names, manifestName), files, 0)
}

// changeDB führt SQL in der gesicherten Datenbank aus.
func changeDB(t *testing.T, q string) func(map[string][]byte, *Manifest) {
	return func(files map[string][]byte, _ *Manifest) {
		path := filepath.Join(t.TempDir(), "x.db")
		os.WriteFile(path, files[dbName], 0o600)
		db, err := openSQLite(path, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
		db.Close()
		files[dbName], _ = os.ReadFile(path)
	}
}

func TestRejectsBadBackups(t *testing.T) {
	e := newEnv(t, "Neu", imgA)
	good := e.run()
	files := readZip(t, good)
	plain := []string{dbName, uploadsPrefix + imgA, manifestName}
	garbage := filepath.Join(t.TempDir(), "kaputt.zip")
	os.WriteFile(garbage, bytes.Repeat([]byte("x"), 100), 0o600)

	raw, _ := os.ReadFile(good)
	truncated := filepath.Join(t.TempDir(), "halb.zip")
	os.WriteFile(truncated, raw[:len(raw)/2], 0o600)

	with := func(extra string) []string { return append(slices.Clone(plain), extra) }
	cases := map[string]struct{ path, want string }{
		"Müll":              {garbage, "keine gültige"},
		"abgeschnitten":     {truncated, "keine gültige"},
		"zip-slip":          {writeTestZip(t, with("../boese"), files, 0), "Dateinamen"},
		"Unterordner":       {writeTestZip(t, with("uploads/../../boese"), files, 0), "Dateinamen"},
		"absolut":           {writeTestZip(t, with("/etc/passwd"), files, 0), "Dateinamen"},
		"fremd":             {writeTestZip(t, with("run.sh"), files, 0), "Dateinamen"},
		"doppelt":           {writeTestZip(t, with(dbName), files, 0), "doppelte"},
		"Symlink":           {writeTestZip(t, plain, files, fs.ModeSymlink|0o777), "unerlaubte Einträge"},
		"ohne DB":           {writeTestZip(t, []string{manifestName}, files, 0), "keine gültige"},
		"nicht im Manifest": {writeTestZip(t, with(uploadsPrefix+imgB), files, 0), "passen nicht"},
		"Prüfsumme": {writeTestZip(t, plain, map[string][]byte{
			dbName: files[dbName], manifestName: files[manifestName], uploadsPrefix + imgA: []byte("bild-Xeu"),
		}, 0), "beschädigt"},
		"neueres Manifest": {rebuild(t, good, func(_ map[string][]byte, m *Manifest) { m.Schema = storage.LatestVersion() + 1 }), "neueren Version"},
		"neueres Schema":   {rebuild(t, good, changeDB(t, `INSERT INTO schema_migrations VALUES(9999, 'x')`)), "neueren Version"},
		"Format":           {rebuild(t, good, func(_ map[string][]byte, m *Manifest) { m.Format = 2 }), "Unbekanntes"},
		"kein Admin":       {rebuild(t, good, changeDB(t, `UPDATE users SET is_admin = 0`)), "Administrator"},
		"Tabelle fehlt":    {rebuild(t, good, changeDB(t, `DROP TABLE todos`)), "fehlt die Tabelle"},
		"Fremdschlüssel":   {rebuild(t, good, changeDB(t, `INSERT INTO cars(owner_id, manufacturer, model) VALUES(99, 'a', 'b')`)), "beschädigt"},
		"kein SQLite":      {rebuild(t, good, func(f map[string][]byte, _ *Manifest) { f[dbName] = []byte("hallo welt, keine Datenbank") }), "keine SQLite"},
		"kaputte DB": {rebuild(t, good, func(f map[string][]byte, _ *Manifest) {
			f[dbName] = append(slices.Clone(f[dbName][:100]), bytes.Repeat([]byte{7}, 8000)...)
		}), "beschädigt"},
	}
	for name, c := range cases {
		_, err := e.s.CheckFile(context.Background(), c.path)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if names := dirNames(t, restoreDir(e.dir)); len(names) != 0 {
			t.Errorf("%s: Reste %v", name, names)
		}
	}
	if exists(filepath.Join(e.dir, "boese")) || Pending(e.dir) {
		t.Error("etwas wurde verändert")
	}
}

func TestRejectsBombs(t *testing.T) {
	e := newEnv(t, "Neu", "")
	// Angeblich 5 GB groß.
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range []string{dbName, manifestName} {
		if _, err := z.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Deflate, UncompressedSize64: 5 << 30}); err != nil {
			t.Fatal(err)
		}
	}
	z.Close()
	huge := filepath.Join(t.TempDir(), "bombe.zip")
	os.WriteFile(huge, buf.Bytes(), 0o600)
	if _, err := e.s.CheckFile(context.Background(), huge); err == nil || !strings.Contains(err.Error(), "zu groß") {
		t.Errorf("Bombe: %v", err)
	}

	// Ein riesiges Inhaltsverzeichnis wird gar nicht erst gelesen.
	buf.Reset()
	z = zip.NewWriter(&buf)
	long := strings.Repeat("x", 1000)
	for range 10_000 {
		z.CreateHeader(&zip.FileHeader{Name: long})
	}
	z.Close()
	many := filepath.Join(t.TempDir(), "viele.zip")
	os.WriteFile(many, buf.Bytes(), 0o600)
	if _, err := e.s.CheckFile(context.Background(), many); err != errTooBig {
		t.Errorf("Inhaltsverzeichnis: %v", err)
	}

	good := e.run()
	freeSpace = func(string) (uint64, bool) { return 10, true }
	defer func() { freeSpace = diskFree }()
	if _, err := e.s.CheckFile(context.Background(), good); err == nil || !strings.Contains(err.Error(), errNoSpace) {
		t.Errorf("Speicherplatz: %v", err)
	}
}

// prepare bestätigt eine Wiederherstellung von "Neu" über "Alt" und schließt die
// Datenbank wie beim Herunterfahren.
func prepare(t *testing.T) *env {
	t.Helper()
	source := newEnv(t, "Neu", imgB).run()
	e := newEnv(t, "Alt", imgA)
	st, err := e.s.CheckFile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if st.Preview.Counts != (Counts{Users: 1, Cars: 1, Images: 1}) || st.Preview.AppVersion != "v2.6.0" {
		t.Fatalf("Vorschau: %+v", st.Preview)
	}
	restarted := false
	e.s.Restart = func() { restarted = true }
	if e.s.Confirm(context.Background(), st.Token, "ja") == nil || e.s.Confirm(context.Background(), "falsch", ConfirmWord) == nil {
		t.Fatal("ohne gültige Bestätigung angenommen")
	}
	if err := e.s.Confirm(context.Background(), st.Token, ConfirmWord); err != nil {
		t.Fatal(err)
	}
	if !restarted || !Pending(e.dir) || e.s.Run(context.Background()) == nil {
		t.Fatal("Neustart nicht vorgemerkt")
	}
	e.db.Close()
	return e
}

// clone kopiert den Datenordner; Service und Datenbank gehören nicht dazu.
func (e *env) clone() *env {
	e.t.Helper()
	dir := e.t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(e.dir)); err != nil {
		e.t.Fatal(err)
	}
	return &env{t: e.t, dir: dir}
}

// check verlangt einen vollständigen Stand: Datenbank und Bilder passen zusammen.
func check(t *testing.T, e *env, want string) {
	t.Helper()
	image := map[string]string{"Alt": imgA, "Neu": imgB}[want]
	db, err := openSQLite(filepath.Join(e.dir, dbName), "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var user, file string
	var sessions int
	if err := db.QueryRow(`SELECT name, (SELECT file_name FROM attachments), (SELECT COUNT(*) FROM sessions) FROM users`).
		Scan(&user, &file, &sessions); err != nil {
		t.Fatal(err)
	}
	wantSessions := map[string]int{"Alt": 1, "Neu": 0}[want]
	if user != want || file != image || sessions != wantSessions {
		t.Fatalf("Datenbank: %s %s %d, erwartet %s", user, file, sessions, want)
	}
	if names := dirNames(t, filepath.Join(e.dir, "uploads")); !slices.Equal(names, []string{image}) {
		t.Fatalf("Bilder: %v", names)
	}
	if names := dirNames(t, restoreDir(e.dir)); !slices.Equal(names, []string{"result.json"}) {
		t.Fatalf("Reste: %v", names)
	}
}

func TestRestore(t *testing.T) {
	e := prepare(t)
	if err := ApplyPending(e.dir); err != nil {
		t.Fatal(err)
	}
	check(t, e, "Neu")
	if res := readRestoreResult(e.dir); res == nil || !res.OK {
		t.Fatalf("Ergebnis: %+v", res)
	}
	var pre []string
	for _, name := range dirNames(t, filepath.Join(e.dir, "backups")) {
		if preRestoreName.MatchString(name) {
			pre = append(pre, name)
		}
	}
	if len(pre) != 1 || string(readZip(t, filepath.Join(e.dir, "backups", pre[0]))[uploadsPrefix+imgA]) != "bild-Alt" {
		t.Fatalf("Sicherung vorher: %v", pre)
	}
	if err := ApplyPending(e.dir); err != nil {
		t.Fatal(err)
	}
	check(t, e, "Neu")
}

type crash struct{ step string }

// applyUntil bricht ApplyPending nach dem n-ten Schritt ab.
func applyUntil(t *testing.T, dir string, n int) (crashed string) {
	t.Helper()
	count := 0
	step = func(s string) {
		if count++; count == n {
			panic(crash{s})
		}
	}
	defer func() {
		step = func(string) {}
		if r := recover(); r != nil {
			crashed = r.(crash).step
		}
	}()
	if err := ApplyPending(dir); err != nil {
		t.Fatal(err)
	}
	return ""
}

func TestInterruptedRestore(t *testing.T) {
	base := prepare(t)
	for n := 1; ; n++ {
		e := base.clone()
		at := applyUntil(t, e.dir, n)
		if at == "" {
			if n < 8 {
				t.Fatalf("nur %d Schritte", n-1)
			}
			return
		}
		if err := ApplyPending(e.dir); err != nil {
			t.Fatalf("nach Abbruch bei %q: %v", at, err)
		}
		t.Logf("Abbruch %d: %s", n, at)
		check(t, e, "Neu")
	}
}

// Scheitert das Einspielen, kommt der alte Stand zurück, auch wenn dabei
// wieder abgebrochen wird.
func TestFailedRestoreRollsBack(t *testing.T) {
	failures := map[string]func(from, to string) error{
		"alte DB verschieben": func(from, to string) error {
			if filepath.Base(from) == dbName && filepath.Base(filepath.Dir(to)) == "old" {
				return errors.New("kaputt")
			}
			return os.Rename(from, to)
		},
		"Bilder einsetzen": func(from, to string) error {
			if filepath.Base(from) == "uploads" && strings.HasPrefix(filepath.Base(filepath.Dir(from)), "staged-") {
				return errors.New("kaputt")
			}
			return os.Rename(from, to)
		},
		"DB einsetzen": func(from, to string) error {
			if filepath.Base(from) == dbName && strings.HasPrefix(filepath.Base(filepath.Dir(from)), "staged-") {
				return errors.New("kaputt")
			}
			return os.Rename(from, to)
		},
		"DB öffnen": func(from, to string) error {
			if filepath.Base(from) == dbName && strings.HasPrefix(filepath.Base(filepath.Dir(from)), "staged-") {
				os.WriteFile(from, bytes.Repeat([]byte("kaputt"), 1000), 0o600)
			}
			return os.Rename(from, to)
		},
	}
	base := prepare(t)
	for name, fail := range failures {
		for n := 1; ; n++ {
			e := base.clone()
			rename = fail
			at := applyUntil(t, e.dir, n)
			// Nach dem Abbruch besteht der Fehler weiter.
			if err := ApplyPending(e.dir); err != nil {
				t.Fatalf("%s, Abbruch bei %q: %v", name, at, err)
			}
			rename = os.Rename
			t.Logf("%s, Abbruch %d: %s", name, n, at)
			check(t, e, "Alt")
			if res := readRestoreResult(e.dir); res == nil || res.OK || strings.Contains(res.Message, e.dir) {
				t.Fatalf("%s: Ergebnis %+v", name, res)
			}
			if at == "" {
				break
			}
		}
	}
}

func TestCLI(t *testing.T) {
	source := newEnv(t, "Neu", imgB).run()
	e := newEnv(t, "Alt", imgA)
	var out bytes.Buffer
	ctx := context.Background()

	// Sichern geht bei laufendem Server, wiederherstellen nicht.
	if err := CLIBackup(ctx, e.dir, "", "v2.6.0", &out); err != nil {
		t.Fatal(err)
	}
	if err := CLIRestore(ctx, e.dir, "v2.6.0", source, &out); err == nil || !strings.Contains(err.Error(), "in Benutzung") {
		t.Fatalf("laufender Server: %v", err)
	}
	e.db.Close()
	if err := CLIRestore(ctx, e.dir, "v2.6.0", source, &out); err != nil {
		t.Fatal(err, out.String())
	}
	check(t, e, "Neu")
}

// Startet Pistonary wegen einer zerstörten Datenbank nicht, klappt die
// Wiederherstellung trotzdem und hebt die alten Dateien auf.
func TestCLIRestoreOverBrokenDB(t *testing.T) {
	source := newEnv(t, "Neu", imgB).run()
	e := newEnv(t, "Alt", imgA)
	e.db.Close()
	e.write(dbName, strings.Repeat("kaputt", 1000))
	var out bytes.Buffer
	if err := CLIRestore(context.Background(), e.dir, "v2.6.0", source, &out); err != nil {
		t.Fatal(err, out.String())
	}
	check(t, e, "Neu")
	rescued, _ := filepath.Glob(filepath.Join(e.dir, "backups", "rettung-*", dbName))
	if len(rescued) != 1 {
		t.Fatalf("Rohkopie fehlt: %s", out.String())
	}
	if !exists(filepath.Join(filepath.Dir(rescued[0]), "uploads", imgA)) {
		t.Fatal("Bild nicht gerettet")
	}
}
