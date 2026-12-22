package backup

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// editMarker ändert die Vormerkung in e.
func editMarker(t *testing.T, e *env, change func(*marker)) {
	t.Helper()
	m, err := readMarker(e.dir)
	if err != nil || m == nil {
		t.Fatalf("Marker: %v %v", m, err)
	}
	change(m)
	if err := writeMarker(e.dir, *m); err != nil {
		t.Fatal(err)
	}
}

// fullDisk lässt ab dem n-ten jedes Schreiben scheitern.
func fullDisk(t *testing.T, n int) (hit *bool) {
	count := 0
	hit = new(bool)
	writeFile = func(path string, data []byte) error {
		if count++; count >= n {
			*hit = true
			return &os.PathError{Op: "write", Path: path, Err: syscall.ENOSPC}
		}
		return writeAtomic(path, data)
	}
	t.Cleanup(func() { writeFile = writeAtomic })
	return hit
}

// Eine volle Platte darf nie den Start verhindern: Egal wann sie voll läuft und
// wann zusätzlich abgebrochen wird, am Ende liegt ein vollständiger Stand da.
func TestFullDiskNeverBlocksStart(t *testing.T) {
	base := prepare(t)
	for n := 1; ; n++ {
		var hit *bool
		for crashAt := 1; ; crashAt++ {
			e := base.clone()
			hit = fullDisk(t, n)
			at := applyUntil(t, e.dir, crashAt)
			if at != "" {
				hit = fullDisk(t, 1) // weiterhin voll
				if err := ApplyPending(e.dir); err != nil {
					t.Fatalf("voll ab %d, Abbruch bei %q: %v", n, at, err)
				}
			}
			if Pending(e.dir) {
				t.Fatalf("voll ab %d, Abbruch bei %q: Marker bleibt", n, at)
			}
			name := userName(t, e.dir)
			image := map[string]string{"Alt": imgA, "Neu": imgB}[name]
			if !exists(filepath.Join(e.dir, "uploads", image)) {
				t.Fatalf("voll ab %d, Abbruch bei %q: Bilder passen nicht zu %s", n, at, name)
			}
			if at == "" {
				break
			}
		}
		if !*hit {
			writeFile = writeAtomic
			if n < 5 {
				t.Fatalf("nur %d Schreibvorgänge", n-1)
			}
			return
		}
	}
}

// Ohne dauerhaften Marker für den Rückweg wird nichts zurückgerollt.
func TestNoRollbackWithoutMarker(t *testing.T) {
	e := prepare(t)
	fullDisk(t, 3) // nach dem vorbereiteten und dem Marker "old"
	rename = func(from, to string) error {
		if filepath.Base(from) == "rollback.json" {
			return syscall.EIO
		}
		return os.Rename(from, to)
	}
	defer func() { rename = os.Rename }()
	if err := ApplyPending(e.dir); err == nil {
		t.Fatal("kein Fehler")
	}
	if !exists(filepath.Join(e.dir, "restore", "old", dbName)) || exists(filepath.Join(e.dir, dbName)) {
		t.Fatal("ohne Marker zurückgerollt")
	}
	rename, writeFile = os.Rename, writeAtomic
	if err := ApplyPending(e.dir); err != nil {
		t.Fatal(err)
	}
	check(t, e, "Neu")
}

func TestOutdatedMarkerIsDropped(t *testing.T) {
	base := prepare(t)
	defer func() { clock = time.Now }()
	at := func(d time.Duration) func() time.Time { return func() time.Time { return time.Now().Add(d) } }
	for name, c := range map[string]struct {
		clock  func() time.Time
		change func(e *env)
		want   string
	}{
		"zu alt":         {at(2 * time.Hour), func(*env) {}, "älter als eine Stunde"},
		"Uhr zurück":     {at(-2 * time.Hour), func(*env) {}, "älter als eine Stunde"},
		"ohne Zeitpunkt": {time.Now, func(e *env) { editMarker(t, e, func(m *marker) { m.CreatedAt = time.Time{} }) }, "älter als eine Stunde"},
		"neue Daten": {time.Now, func(e *env) {
			db, err := openSQLite(filepath.Join(e.dir, dbName), "")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.Exec(`UPDATE cars SET notes = 'nach der Bestätigung'`); err != nil {
				t.Fatal(err)
			}
		}, "noch geändert"},
	} {
		e := base.clone()
		clock = c.clock
		c.change(e)
		if err := ApplyPending(e.dir); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if res := readRestoreResult(e.dir); res == nil || res.OK || !strings.Contains(res.Message, c.want) {
			t.Errorf("%s: %+v", name, res)
		}
		check(t, e, "Alt")
	}
}

// Sitzungen und der Stand der Sicherung zählen nicht als neue Daten.
func TestFingerprintIgnoresHousekeeping(t *testing.T) {
	e := newEnv(t, "Alt", "")
	path, ctx := filepath.Join(e.dir, dbName), context.Background()
	one, err := fingerprint(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`DELETE FROM sessions`)
	e.run()
	if two, _ := fingerprint(ctx, path); two != one {
		t.Error("Sitzungen oder Sicherungsstand zählen mit")
	}
	e.exec(`UPDATE cars SET notes = 'x'`)
	if three, _ := fingerprint(ctx, path); three == one {
		t.Error("Änderung nicht erkannt")
	}
}

// Legt nach einem Abbruch eine ältere Version eine neue Datenbank an, wird sie
// aufgehoben und nicht überschrieben.
func TestUnexpectedDatabaseIsKept(t *testing.T) {
	base := prepare(t)
	seen := 0
	for n := 1; ; n++ {
		e := base.clone()
		at := applyUntil(t, e.dir, n)
		if at == "" {
			break
		}
		if exists(filepath.Join(e.dir, dbName)) {
			continue
		}
		seen++
		e.write(dbName, "fremde Datenbank")
		if err := ApplyPending(e.dir); err != nil {
			t.Fatalf("%s: %v", at, err)
		}
		check(t, e, "Neu")
		found, _ := filepath.Glob(filepath.Join(e.dir, "rettung-*", dbName))
		if len(found) != 1 {
			t.Fatalf("%s: fremde Datenbank verloren", at)
		}
		if b, _ := os.ReadFile(found[0]); string(b) != "fremde Datenbank" {
			t.Fatalf("%s: %q", at, b)
		}
		if res := readRestoreResult(e.dir); !strings.Contains(res.Message, "rettung-") {
			t.Fatalf("%s: %+v", at, res)
		}
	}
	if seen < 2 {
		t.Fatalf("nur %d Abbrüche ohne Datenbank", seen)
	}
}

func TestRestoreCarriesTrashAndSettings(t *testing.T) {
	source := newEnv(t, "Neu", imgB)
	if err := source.s.SaveSettings(context.Background(), Settings{Enabled: true, Time: "01:00", Keep: 3}); err != nil {
		t.Fatal(err)
	}
	zip := source.run()
	e := newEnv(t, "Alt", imgA)
	e.write("uploads/.trash/"+imgB, "Papierkorb")
	want := Settings{Enabled: true, Time: "04:00", Keep: 90}
	if err := e.s.SaveSettings(context.Background(), want); err != nil {
		t.Fatal(err)
	}
	own := filepath.Base(e.run())
	st, err := e.s.CheckFile(context.Background(), zip)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.Confirm(context.Background(), st.Token, ConfirmWord); err != nil {
		t.Fatal(err)
	}
	e.db.Close()
	if err := ApplyPending(e.dir); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(e.dir, "uploads", ".trash", imgB)) {
		t.Error("Papierkorb verloren")
	}
	db, err := openSQLite(filepath.Join(e.dir, dbName), "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	set, res, err := store{db}.load(context.Background())
	if err != nil || set != want || !slices.Equal(res.Own, []string{own}) || res.Error != "" {
		t.Fatalf("Einstellungen: %+v %+v %v", set, res, err)
	}
	if userName(t, e.dir) != "Neu" {
		t.Fatal("nicht eingespielt")
	}
}

// Auch die älteste Sicherheitskopie lässt sich wiederherstellen; aufgeräumt wird
// erst danach.
func TestPreRestorePrunedOnlyAfterSuccess(t *testing.T) {
	zip := newEnv(t, "Neu", imgB).run()
	e := newEnv(t, "Alt", imgA)
	raw, _ := os.ReadFile(zip)
	var names []string
	for i := range keepSafety {
		// Aus der Zukunft: Die neue Kopie sieht dagegen am ältesten aus.
		name := "pre-restore-" + time.Date(2090, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(stampLayout) + ".zip"
		names = append(names, name)
		e.write("backups/"+name, string(raw))
	}
	st, err := e.s.Check(context.Background(), names[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.Confirm(context.Background(), st.Token, ConfirmWord); err != nil {
		t.Fatal(err)
	}
	m, _ := readMarker(e.dir)
	have := dirNames(t, e.s.Dir())
	if len(have) != keepSafety+1 || !slices.Contains(have, m.Safety) {
		t.Fatalf("vor dem Einspielen aufgeräumt: %v (%s)", have, m.Safety)
	}
	e.db.Close()
	if err := ApplyPending(e.dir); err != nil {
		t.Fatal(err)
	}
	check(t, e, "Neu")
	if have = dirNames(t, e.s.Dir()); !slices.Contains(have, m.Safety) {
		t.Fatalf("Sicherheitskopie gelöscht: %v", have)
	}
}

func TestUnreadableMarkerNamesWayOut(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.db.Close()
	e.write("restore/pending.json", "{")
	err := ApplyPending(e.dir)
	if err == nil || !strings.Contains(err.Error(), markerPath(e.dir)+" zu löschen") {
		t.Fatalf("%v", err)
	}
}
