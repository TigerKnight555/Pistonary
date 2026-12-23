package backup

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Zwei Installationen mit demselben zweiten Ziel überschreiben sich nicht, auch
// nicht bei gleichem Namen.
func TestSharedSecondTargetNeverReplaces(t *testing.T) {
	shared := t.TempDir()
	at := time.Date(2026, 6, 1, 2, 30, 0, 0, time.UTC)
	var envs []*env
	var copies [][]byte
	for _, name := range []string{"Alt", "Neu"} {
		e := newEnv(t, name, "")
		e.s.SecondDir, e.s.Location = shared, time.UTC
		e.s.Now = func() time.Time { return at }
		e.run()
		envs = append(envs, e)
		b, _ := os.ReadFile(filepath.Join(shared, prefixBackup+at.Format(stampLayout)+".zip"))
		copies = append(copies, b)
	}
	if got := dirNames(t, shared); len(got) != 2 || string(copies[0]) != string(copies[1]) {
		t.Fatalf("überschrieben: %v", got)
	}
	st, err := envs[1].s.store.loadSecond(bg)
	want := prefixBackup + at.Add(time.Second).Format(stampLayout) + ".zip"
	if err != nil || !slices.Equal(st.Own, []string{want}) || st.Error != "" {
		t.Fatalf("%+v %v", st, err)
	}
}

// Was ein paralleler Prozess einträgt, geht beim Speichern nicht verloren, und
// der Name im zweiten Ziel steht schon vor dem Kopieren fest.
func TestOwnListsAreMerged(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.s.SecondDir = t.TempDir()
	other := prefixBackup + "20200101-000000.zip"
	var early []string
	step = func(s string) {
		switch s {
		case "snapshot":
			e.write("backups/"+other, "x")
			if err := e.s.store.saveResult(bg, Result{Own: []string{other}}); err != nil {
				t.Error(err)
			}
		case "copy":
			st, _ := e.s.store.loadSecond(bg)
			early = st.Own
			os.WriteFile(filepath.Join(e.s.SecondDir, other), []byte("x"), 0o600)
			e.s.store.saveJSON(bg, keySecond, secondState{Own: append(slices.Clone(early), other)})
		}
	}
	defer func() { step = func(string) {} }()
	name := filepath.Base(e.run())
	_, res, _ := e.s.store.load(bg)
	second, _ := e.s.store.loadSecond(bg)
	for _, own := range [][]string{res.Own, second.Own} {
		if !slices.Contains(own, name) || !slices.Contains(own, other) {
			t.Errorf("%v", own)
		}
	}
	if !slices.Equal(early, []string{name}) {
		t.Errorf("vor dem Kopieren: %v", early)
	}
}

func TestConfirmDropsOldResult(t *testing.T) {
	e := newEnv(t, "Alt", "")
	zip := e.run()
	e.write("restore/result.json", `{"ok":true,"message":"alt"}`)
	st, err := e.s.CheckFile(bg, zip)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.Confirm(bg, st.Token, ConfirmWord); err != nil {
		t.Fatal(err)
	}
	if res := readRestoreResult(e.dir); res != nil {
		t.Fatalf("alter Ausgang gilt noch: %+v", res)
	}
}

func TestResultNamesUnrestorableSafetyCopy(t *testing.T) {
	zip := newEnv(t, "Neu", "").run()
	e := newEnv(t, "Alt", "")
	e.exec(`UPDATE users SET is_admin = 0`)
	st, err := e.s.CheckFile(bg, zip)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.Confirm(bg, st.Token, ConfirmWord); err != nil {
		t.Fatal(err)
	}
	e.db.Close()
	if err := ApplyPending(e.dir); err != nil {
		t.Fatal(err)
	}
	if res := readRestoreResult(e.dir); res == nil || !res.OK || !strings.Contains(res.Message, "keinen Administrator") {
		t.Fatalf("%+v", res)
	}
}

// Lässt sich auf voller Platte kein Ordner mehr anlegen, startet der Server
// trotzdem: Der Rettungsordner steht schon bereit.
func TestRescueNeedsNoSpaceLater(t *testing.T) {
	base := prepare(t)
	defer func() { mkdir = os.Mkdir }()
	seen := 0
	for n := 1; ; n++ {
		mkdir = os.Mkdir
		e := base.clone()
		if applyUntil(t, e.dir, n) == "" {
			break
		}
		if exists(filepath.Join(e.dir, dbName)) {
			continue
		}
		seen++
		e.write(dbName, "fremde Datenbank")
		mkdir = func(string, os.FileMode) error { return syscall.ENOSPC }
		if err := ApplyPending(e.dir); err != nil {
			t.Fatal(err)
		}
		check(t, e, "Neu")
		if found, _ := filepath.Glob(filepath.Join(e.dir, "rettung-*", dbName)); len(found) != 1 {
			t.Fatal("fremde Datenbank verloren")
		}
	}
	if seen == 0 {
		t.Fatal("kein passender Abbruch")
	}
}

func TestUnusedRescueFolderIsRemoved(t *testing.T) {
	e := prepare(t)
	if err := ApplyPending(e.dir); err != nil {
		t.Fatal(err)
	}
	if found, _ := filepath.Glob(filepath.Join(e.dir, "rettung-*")); len(found) != 0 {
		t.Fatal(found)
	}
}

// Wird das Einspielen immer wieder abgebrochen, kommt nach drei Versuchen der
// alte Stand zurück.
func TestRepeatedlyKilledRestoreRollsBack(t *testing.T) {
	e := prepare(t)
	defer func() { step = func(string) {} }()
	apply := func() (killed bool) {
		defer func() { killed = recover() != nil }()
		if err := ApplyPending(e.dir); err != nil {
			t.Fatal(err)
		}
		return false
	}
	step = func(s string) {
		if s == "opened" {
			panic(crash{s})
		}
	}
	for i := range 3 {
		if !apply() {
			t.Fatalf("Versuch %d nicht abgebrochen", i+1)
		}
	}
	if apply() {
		t.Fatal("vierter Versuch spielt wieder ein")
	}
	if res := readRestoreResult(e.dir); res == nil || res.OK || !strings.Contains(res.Message, "dreimal") {
		t.Fatalf("%+v", res)
	}
	if name := userName(t, e.dir); name != "Alt" || !exists(filepath.Join(e.dir, "uploads", imgA)) || Pending(e.dir) {
		t.Fatal(name)
	}
}

func TestLeftoversAreRemoved(t *testing.T) {
	e := newEnv(t, "Alt", "")
	old := "backups/" + tmpPrefix + "alt"
	e.write(old, "x")
	past := time.Now().Add(-2 * time.Hour)
	os.Chtimes(filepath.Join(e.dir, old), past, past)
	e.run()
	if exists(filepath.Join(e.dir, old)) {
		t.Error("alter Rest bleibt beim Sichern liegen")
	}
	// Beim Start benutzt niemand sonst die Daten: auch frische Reste gehen.
	e.write("backups/"+tmpPrefix+"neu", "x")
	e.db.Close()
	release, err := Prepare(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if exists(filepath.Join(e.dir, "backups", tmpPrefix+"neu")) {
		t.Error("Rest bleibt beim Start liegen")
	}
}

func TestGuardAnswersAtOnce(t *testing.T) {
	e := newEnv(t, "Alt", "")
	h := e.s.Guard(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	e.s.writes.RLock() // eine laufende schreibende Anfrage
	frozen := make(chan func())
	go func() { frozen <- e.s.freeze() }()
	for e.s.writes.TryRLock() { // bis das Sperren wartet
		e.s.writes.RUnlock()
		time.Sleep(time.Millisecond)
	}
	code := make(chan int)
	go func() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/cars", nil))
		code <- rec.Code
	}()
	select {
	case got := <-code:
		if got != 503 {
			t.Error(got)
		}
		e.s.writes.RUnlock()
	case <-time.After(5 * time.Second):
		t.Error("wartet auf die Sperre")
		e.s.writes.RUnlock()
		<-code
	}
	(<-frozen)()
}

func TestWithoutFileLocks(t *testing.T) {
	lockFile = func(*os.File, bool) error { return fmt.Errorf("flock: %w", errors.ErrUnsupported) }
	defer func() { lockFile = tryLock }()

	e := prepare(t)
	release, err := Prepare(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if res := readRestoreResult(e.dir); res == nil || res.OK || !strings.Contains(res.Message, "Dateisperren") {
		t.Fatalf("%+v", res)
	}
	check(t, e, "Alt")

	source := newEnv(t, "Neu", imgB).run()
	var out strings.Builder
	if err := CLIRestore(bg, e.dir, "v", source, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Warnung") || !strings.Contains(out.String(), "Dateisperren") || userName(t, e.dir) != "Neu" {
		t.Fatal(out.String())
	}
}

// Scheitert die Kopie, bleibt der Name nicht als eigener stehen: Eine andere
// Installation könnte ihn später belegen.
func TestFailedCopyForgetsName(t *testing.T) {
	e := newEnv(t, "Alt", "")
	e.s.SecondDir = t.TempDir()
	step = func(s string) {
		if s == "copy" {
			matches, _ := filepath.Glob(filepath.Join(e.s.Dir(), "*.zip"))
			os.Remove(matches[0])
		}
	}
	defer func() { step = func(string) {} }()
	if err := e.s.Run(bg); err != nil {
		t.Fatal(err)
	}
	st, _ := e.s.store.loadSecond(bg)
	if len(st.Own) != 0 || st.Error == "" || len(dirNames(t, e.s.SecondDir)) != 0 {
		t.Fatalf("%+v", st)
	}
}
