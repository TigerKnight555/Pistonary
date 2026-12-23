package backup

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/storage"
)

var bg = context.Background()

func fakeBackups(prefix string, from time.Time, n int) (names []string) {
	for i := range n {
		names = append(names, prefix+from.AddDate(0, 0, i).Format(stampLayout)+".zip")
	}
	return names
}

// Geht die Uhr nach, sieht die neue Sicherung am ältesten aus. Sie bleibt.
func TestClockBehindKeepsNewBackup(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.s.SecondDir = t.TempDir()
	own := fakeBackups(prefixBackup, time.Date(2090, 1, 1, 2, 30, 0, 0, time.UTC), 5)
	for _, name := range own {
		e.write("backups/"+name, "x")
		os.WriteFile(filepath.Join(e.s.SecondDir, name), nil, 0o600)
	}
	e.s.store.saveResult(bg, Result{Own: own})
	e.s.store.saveJSON(bg, keySecond, secondState{Own: own})
	e.s.SaveSettings(bg, Settings{Enabled: true, Time: "02:30", Keep: 2})
	name := filepath.Base(e.run())
	for _, dir := range []string{e.s.Dir(), e.s.SecondDir} {
		want := append(slices.Clone(own[3:]), name)
		got := dirNames(t, dir)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%v, erwartet %v", got, want)
		}
	}
}

func TestExpiredKeepsOnePerDay(t *testing.T) {
	names := []string{ // neueste zuerst
		"pistonary-20260105-120000.zip", "pistonary-20260105-110000.zip", "pistonary-20260105-100000.zip",
		"pistonary-20260104-023000.zip", "pistonary-20260104-010000.zip", "pistonary-20260103-023000.zip", "pistonary-20260102-023000.zip",
	}
	got := expired(names, 3, names[0])
	if !slices.Equal(got, []string{names[4], names[6]}) {
		t.Fatalf("%v", got)
	}
}

// Eine neue Installation löscht nichts, was eine frühere ins zweite Ziel gelegt hat.
func TestForeignHistoryStays(t *testing.T) {
	e := newEnv(t, "Leer", "")
	e.s.SecondDir = t.TempDir()
	old := fakeBackups(prefixBackup, time.Date(2026, 1, 1, 2, 30, 0, 0, time.UTC), 30)
	for _, name := range old {
		os.WriteFile(filepath.Join(e.s.SecondDir, name), nil, 0o600)
	}
	e.s.SaveSettings(bg, Settings{Enabled: true, Time: "02:30", Keep: 1})
	e.run()
	e.run()
	got := dirNames(t, e.s.SecondDir)
	for _, name := range old {
		if !slices.Contains(got, name) {
			t.Fatalf("%s gelöscht", name)
		}
	}
	if len(got) != len(old)+1 {
		t.Fatalf("eigene nicht aufgeräumt: %v", got[len(old)-1:])
	}
}

func TestShrunkenDataHoldsPruning(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.exec(`INSERT INTO cars(owner_id, manufacturer, model) VALUES(1, 'a', 'b'), (1, 'a', 'c'), (1, 'a', 'd')`)
	e.s.SaveSettings(bg, Settings{Enabled: true, Time: "02:30", Keep: 1})
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	e.s.Now = func() time.Time { return now }
	e.run()
	e.exec(`DELETE FROM cars WHERE id > 1`)
	for range 3 {
		now = now.AddDate(0, 0, 1)
		e.run()
	}
	if st := e.status(); len(st.Files) != 4 || !strings.Contains(st.Warning, "deutlich weniger") {
		t.Fatalf("%d Dateien, %q", len(st.Files), st.Warning)
	}
	now = now.Add(holdFor)
	e.run()
	if st := e.status(); len(st.Files) != 1 || st.Warning != "" {
		t.Fatalf("nach der Frist: %d Dateien, %q", len(st.Files), st.Warning)
	}
}

func TestUnrestorableBackupWarnsAndKeepsOld(t *testing.T) {
	for name, c := range map[string]struct{ sql, want string }{
		"kein Admin":       {`UPDATE users SET is_admin = 0`, "keinen Administrator"},
		"neuere Datenbank": {`INSERT INTO schema_migrations VALUES(9999, 'x')`, "neueren Version"},
		"fremder Trigger":  {`CREATE TRIGGER x AFTER INSERT ON cars BEGIN DELETE FROM users; END`, "anders aufgebaut"},
	} {
		e := newEnv(t, "Alt", "")
		e.s.SaveSettings(bg, Settings{Enabled: true, Time: "02:30", Keep: 1})
		e.run()
		e.exec(c.sql)
		e.run()
		if st := e.status(); len(st.Files) != 2 || st.Error != "" || !strings.Contains(st.Warning, c.want) {
			t.Errorf("%s: %d Dateien, %+v", name, len(st.Files), st.Result)
		}
	}
}

func TestTooBigForUIWorksOnCLI(t *testing.T) {
	for name, small := range map[string]limits{
		"Inhalt":      {unpacked: 1000, directory: 8 << 20, manifest: 4 << 20},
		"Verzeichnis": {unpacked: 4 << 30, directory: 10, manifest: 4 << 20},
		"Manifest":    {unpacked: 4 << 30, directory: 8 << 20, manifest: 10},
	} {
		old := uiLimits
		uiLimits = small
		source := newEnv(t, "Neu", imgB)
		zip := source.run()
		st := source.status()
		_, err := source.s.CheckFile(bg, zip)
		e := newEnv(t, "Alt", imgA)
		e.db.Close()
		cli := CLIRestore(bg, e.dir, "v", zip, &strings.Builder{})
		uiLimits = old
		if !strings.Contains(st.Warning, "Kommandozeile") || !errors.Is(err, errTooBig) || cli != nil {
			t.Fatalf("%s: %q, %v, %v", name, st.Warning, err, cli)
		}
		check(t, e, "Neu")
	}
}

// oldDatabase baut den Datenordner einer Version mit dem Migrationsstand version.
func oldDatabase(t *testing.T, version int) string {
	t.Helper()
	objects, applied, err := storage.SchemaAt(bg, version)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	db, err := openSQLite(filepath.Join(dir, dbName), "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, kind := range []string{"table ", "index "} {
		for key, value := range objects {
			_, sql, _ := strings.Cut(value, ": ")
			if strings.HasPrefix(key, kind) && sql != "" && !strings.Contains(key, " sqlite_") {
				if _, err := db.Exec(sql); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for _, v := range applied {
		db.Exec(`INSERT INTO schema_migrations VALUES(?, 'x')`, v)
	}
	if _, err := db.Exec(`INSERT INTO users(name, email, password_hash) VALUES('Neu', 'a@example.org', 'h')`); err != nil {
		t.Fatal(err)
	}
	if version >= 3 {
		db.Exec(`UPDATE users SET is_admin = 1`)
	}
	return dir
}

// Sicherungen jeder früheren Version lassen sich anlegen und wiederherstellen.
func TestOldSchemas(t *testing.T) {
	for version := 1; version < storage.LatestVersion(); version++ {
		dir := oldDatabase(t, version)
		var out strings.Builder
		if err := CLIBackup(bg, dir, "", "v2.0.0", &out); err != nil || strings.Contains(out.String(), "Warnung") {
			t.Fatalf("Stand %d: %v %s", version, err, out.String())
		}
		zips, _ := filepath.Glob(filepath.Join(dir, "backups", "pistonary-*.zip"))
		e := newEnv(t, "Alt", imgA)
		e.db.Close()
		if err := CLIRestore(bg, e.dir, "v", zips[0], &out); err != nil {
			t.Fatalf("Stand %d: %v", version, err)
		}
		if name := userName(t, e.dir); name != "Neu" {
			t.Fatalf("Stand %d: %s", version, name)
		}
	}
}

func TestRejectsTamperedSchema(t *testing.T) {
	e := newEnv(t, "Neu", imgA)
	good := e.run()
	for name, sql := range map[string]string{
		"Trigger":           `CREATE TRIGGER x AFTER DELETE ON sessions BEGIN DELETE FROM cars; END`,
		"Sicht":             `CREATE VIEW v AS SELECT * FROM users`,
		"fremde Tabelle":    `CREATE TABLE fremd(x)`,
		"virtuelle Tabelle": `CREATE VIRTUAL TABLE f USING fts5(x)`,
		"Spalte fehlt":      `ALTER TABLE cars DROP COLUMN notes`,
		"Index fehlt":       `DROP INDEX idx_cars_owner`,
		"Lücke":             `DELETE FROM schema_migrations WHERE version = 7`,
		"Migrationstabelle": `DROP TABLE schema_migrations; CREATE VIEW schema_migrations AS SELECT 10 AS version`,
	} {
		_, err := e.s.CheckFile(bg, rebuild(t, good, changeDB(t, sql)))
		var ok bool
		if err != nil {
			for _, want := range []string{"anders aufgebaut", "fehlen einzelne Migrationen", "fehlt die Tabelle"} {
				ok = ok || strings.Contains(err.Error(), want)
			}
		}
		if !ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Leerraum und Kommentare zählen nicht.
	same := rebuild(t, good, changeDB(t, `DROP INDEX idx_cars_owner; CREATE INDEX idx_cars_owner  ON cars(owner_id) /* x */`))
	if _, err := e.s.CheckFile(bg, same); err != nil {
		t.Errorf("gleicher Aufbau: %v", err)
	}
}

func TestManifestWithManyTinyEntries(t *testing.T) {
	e := newEnv(t, "Neu", "")
	files := readZip(t, e.run())
	for _, entry := range []string{"{},", "null,", `"",`} {
		files[manifestName] = []byte(`{"format":1,"files":[` + strings.Repeat(entry, 200_000) + `{}]}`)
		path := writeTestZip(t, []string{dbName, manifestName}, files, 0)
		if _, err := e.s.CheckFile(bg, path); err != errNotBackup {
			t.Errorf("%q: %v", entry, err)
		}
	}
}

func TestGuardFreezesWrites(t *testing.T) {
	source := newEnv(t, "Neu", imgB).run()
	e := newEnv(t, "Alt", imgA)
	entered, leave := make(chan bool), make(chan bool)
	h := e.s.Guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/langsam" {
			entered <- true
			<-leave
			e.exec(`UPDATE cars SET notes = 'noch rechtzeitig'`)
		}
	}))
	call := func(method, path string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec.Code
	}
	st, err := e.s.CheckFile(bg, source)
	if err != nil {
		t.Fatal(err)
	}
	// Scheitert die Bestätigung, geht es normal weiter und kein Marker bleibt.
	writeFile = func(path string, b []byte) error { return errors.Join(writeAtomic(path, b), syscall.EIO) }
	err = e.s.Confirm(bg, st.Token, ConfirmWord)
	writeFile = writeAtomic
	if err == nil || Pending(e.dir) || call("POST", "/api/cars") != 200 {
		t.Fatalf("nach Fehlschlag: %v", err)
	}

	go call("POST", "/api/langsam")
	<-entered
	confirmed := make(chan error)
	go func() { confirmed <- e.s.Confirm(bg, st.Token, ConfirmWord) }()
	for !e.s.frozen.Load() {
		time.Sleep(time.Millisecond)
	}
	leave <- true
	if err := <-confirmed; err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{"POST", "/api/cars", 503}, {"DELETE", "/api/cars/1", 503}, {"POST", "/api/auth/login", 503},
		{"PUT", "/api/system/backup/settings", 503}, {"GET", "/api/cars", 200}, {"POST", "/api/system/backup/restore/confirm", 200},
	} {
		if got := call(c.method, c.path); got != c.want {
			t.Errorf("%s %s: %d", c.method, c.path, got)
		}
	}
	// Der laufende Schreibvorgang ist in der Sicherheitskopie.
	m, _ := readMarker(e.dir)
	path := filepath.Join(t.TempDir(), "x.db")
	os.WriteFile(path, readZip(t, filepath.Join(e.s.Dir(), m.Safety))[dbName], 0o600)
	db, _ := openSQLite(path, "")
	defer db.Close()
	var notes string
	if db.QueryRow(`SELECT notes FROM cars`).Scan(&notes); notes != "noch rechtzeitig" {
		t.Fatalf("Notiz: %q", notes)
	}
}

func TestDeadSecondTarget(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.s.SecondDir = t.TempDir()
	hang := make(chan struct{})
	stat = func(path string) (os.FileInfo, error) { <-hang; return os.Stat(path) }
	stall = 50 * time.Millisecond
	defer func() {
		close(hang)
		for e.s.copying.Load() {
			time.Sleep(time.Millisecond)
		}
		stat, stall = os.Stat, 2*time.Minute
	}()

	e.run()
	st := e.status()
	if st.LastSuccess == nil || st.Error != "" || st.SecondError != errStalled.Error() {
		t.Fatalf("%+v %q", st.Result, st.SecondError)
	}
	e.s.Wait() // die Sperre ist frei, obwohl die Kopie noch hängt
	e.run()
	if st = e.status(); st.SecondError != errCopying.Error() || len(st.Files) != 2 {
		t.Fatalf("%q", st.SecondError)
	}
}

func TestShutdownDoesNotWaitForSecondTarget(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.s.SecondDir = t.TempDir()
	hang, reached := make(chan struct{}), make(chan bool, 1)
	stat = func(path string) (os.FileInfo, error) { reached <- true; <-hang; return nil, os.ErrNotExist }
	defer func() {
		close(hang)
		for e.s.copying.Load() {
			time.Sleep(time.Millisecond)
		}
		stat = os.Stat
	}()
	ctx, cancel := context.WithCancel(bg)
	done := make(chan error)
	go func() { done <- e.s.Run(ctx) }()
	<-reached
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("wartet auf das zweite Ziel")
	}
}

func TestFullSecondTargetMakesRoom(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.s.SecondDir = t.TempDir()
	own := fakeBackups(prefixBackup, time.Date(2026, 1, 1, 2, 30, 0, 0, time.UTC), 3)
	fill := func(size int) {
		for _, name := range own {
			os.WriteFile(filepath.Join(e.s.SecondDir, name), make([]byte, size), 0o600)
		}
		e.s.store.saveJSON(bg, keySecond, secondState{Own: own})
	}
	freeSpace = func(dir string) (uint64, bool) {
		if dir == e.s.SecondDir {
			return 0, true
		}
		return diskFree(dir)
	}
	defer func() { freeSpace = diskFree }()

	fill(1) // reicht auch nach dem Löschen nicht: nichts anfassen
	e.run()
	if got := dirNames(t, e.s.SecondDir); !slices.Equal(got, own) || !strings.Contains(e.status().SecondError, errNoSpace) {
		t.Fatalf("%v %q", got, e.status().SecondError)
	}
	fill(1 << 20)
	name := filepath.Base(e.run())
	if got := dirNames(t, e.s.SecondDir); !slices.Equal(got, []string{own[1], own[2], name}) || e.status().SecondError != "" {
		t.Fatalf("%v %q", got, e.status().SecondError)
	}
}

// Stirbt der Server mitten in der Sicherung, zählt das als Fehlversuch.
func TestCrashDuringBackupCounts(t *testing.T) {
	e := newEnv(t, "Alt", "")
	crashing := func() {
		step = func(string) { panic(crash{}) }
		defer func() {
			step = func(string) {}
			recover()
		}()
		e.s.Run(bg)
	}
	crashing()
	st := e.status()
	if st.Failures != 1 || st.Error == "" || st.LastAttempt == nil || !st.NextRun.After(time.Now().Add(50*time.Minute)) {
		t.Fatalf("%+v, nächster Lauf %v", st.Result, st.NextRun)
	}
	// Ein geordneter Abbruch zählt nicht.
	ctx, cancel := context.WithCancel(bg)
	step = func(string) { cancel() }
	err := e.s.Run(ctx)
	step = func(string) {}
	if after := e.status(); err == nil || after.Failures != 1 {
		t.Fatalf("Abbruch: %v %+v", err, after.Result)
	}
	e.run()
	if st = e.status(); st.Failures != 0 || st.Error != "" {
		t.Fatalf("%+v", st.Result)
	}
}

// Lässt sich der Stand nicht speichern, folgt nicht jede Stunde eine Sicherung.
func TestUnrecordedBackupPauses(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.exec(`CREATE TRIGGER voll BEFORE INSERT ON app_settings BEGIN SELECT RAISE(FAIL, 'voll'); END`)
	start := time.Date(2026, 6, 1, 1, 0, 0, 0, time.UTC)
	simulate(t, e, start, start.Add(23*time.Hour))
	if n := len(dirNames(t, e.s.Dir())); n != 1 {
		t.Fatalf("%d Sicherungen", n)
	}
}

func TestNoBackupWithoutUsers(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.exec(`DELETE FROM users`)
	start := time.Date(2026, 6, 1, 1, 0, 0, 0, time.UTC)
	simulate(t, e, start, start.Add(time.Hour))
	if exists(e.s.Dir()) {
		t.Fatal("leere Installation gesichert")
	}
}

func TestReplacedImageRetriesSnapshot(t *testing.T) {
	e := newEnv(t, "Alt", imgA)
	n := 0
	step = func(s string) {
		if n++; n == 1 {
			e.exec(`UPDATE attachments SET file_name = ?`, imgB)
			e.write("uploads/"+imgB, "neu")
			os.Remove(filepath.Join(e.dir, "uploads", imgA))
		}
	}
	defer func() { step = func(string) {} }()
	files := readZip(t, e.run())
	if n != 2 || string(files[uploadsPrefix+imgB]) != "neu" || e.status().Warning != "" {
		t.Fatalf("%d Schnappschüsse, %q", n, e.status().Warning)
	}
	// Dauerhaft fehlende Bilder lösen keinen zweiten Schnappschuss aus.
	os.Remove(filepath.Join(e.dir, "uploads", imgB))
	n = 1
	e.run()
	if n != 2 || !strings.Contains(e.status().Warning, "1 Bild") {
		t.Fatalf("%d, %q", n, e.status().Warning)
	}
}

func TestUploads(t *testing.T) {
	e := newEnv(t, "Alt", "")
	end, err := e.s.beginUpload(10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.beginUpload(10); err != errUploading {
		t.Fatalf("zweiter Upload: %v", err)
	}
	end()
	freeSpace = func(string) (uint64, bool) { return 5, true }
	defer func() { freeSpace = diskFree }()
	if _, err := e.s.beginUpload(10); err == nil || !strings.Contains(err.Error(), errNoSpace) {
		t.Fatalf("voll: %v", err)
	}
	freeSpace = diskFree
	if end, err = e.s.beginUpload(-1); err != nil {
		t.Fatal(err)
	}
	end()
}

func TestExpiredPreviewIsDeleted(t *testing.T) {
	e := newEnv(t, "Alt", "")
	zip := e.run()
	var offset atomic.Int64
	e.s.Now = func() time.Time { return time.Now().Add(time.Duration(offset.Load())) }
	for name, drop := range map[string]func(){
		"Zeitplan":  e.s.dropExpired,
		"Abbrechen": func() { e.s.Cancel("unbekannt") },
	} {
		offset.Store(0)
		if _, err := e.s.CheckFile(bg, zip); err != nil {
			t.Fatal(err)
		}
		drop()
		if len(dirNames(t, restoreDir(e.dir))) != 1 {
			t.Fatalf("%s: gültige Vorschau gelöscht", name)
		}
		offset.Store(int64(2 * time.Hour))
		drop()
		if got := dirNames(t, restoreDir(e.dir)); len(got) != 0 {
			t.Fatalf("%s: %v", name, got)
		}
	}
}

// Herunterfahren bricht eine laufende Prüfung ab, auch wenn der Browser wartet.
func TestShutdownCancelsCheck(t *testing.T) {
	ctx, cancel := context.WithCancel(bg)
	h := &Handler{Service: &Service{ctx: ctx}}
	done := make(chan bool)
	go func() {
		h.answer(httptest.NewRecorder(), func(ctx context.Context) (Staged, error) {
			<-ctx.Done()
			return Staged{}, ctx.Err()
		}, httptest.NewRequest("POST", "/", nil))
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Prüfung läuft weiter")
	}
}

func TestCLIRestorePlainDatabase(t *testing.T) {
	source := newEnv(t, "Neu", "")
	copyPath := filepath.Join(t.TempDir(), "pre-update-v2.4.0-v2.5.0-20260101-000000.db")
	if err := source.db.BackupTo(copyPath); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, "Alt", imgA)
	e.db.Close()
	var out strings.Builder
	if err := CLIRestore(bg, e.dir, "v", copyPath, &out); err != nil {
		t.Fatal(err, out.String())
	}
	if userName(t, e.dir) != "Neu" || !exists(filepath.Join(e.dir, "uploads", imgA)) {
		t.Fatal("Datenbank nicht ersetzt oder Bilder weg")
	}
	if !strings.Contains(out.String(), "Bilder bleiben") {
		t.Error(out.String())
	}
}

// Fehlt die Datenbank ganz, steht kein leerer Fehler in der Meldung, und der
// Papierkorb der Bilder ist in der Rohkopie.
func TestCLIRestoreWithoutDatabase(t *testing.T) {
	source := newEnv(t, "Neu", imgB).run()
	dir := t.TempDir()
	e := &env{t: t, dir: dir}
	e.write("uploads/.trash/"+imgA, "Papierkorb")
	var out strings.Builder
	if err := CLIRestore(bg, dir, "v", source, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "nil") {
		t.Error(out.String())
	}
	if found, _ := filepath.Glob(filepath.Join(dir, "backups", "rettung-*", "uploads", ".trash", imgA)); len(found) != 1 {
		t.Error("Papierkorb fehlt in der Rohkopie")
	}
	if userName(t, dir) != "Neu" {
		t.Error("nicht eingespielt")
	}
}
