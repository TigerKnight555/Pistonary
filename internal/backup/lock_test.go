package backup

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestHelperProcess ist kein Test: Als zweiter Prozess hält es die Daten offen,
// bis die Eingabe endet. "old" steht für eine Version ohne Sperrdatei.
func TestHelperProcess(t *testing.T) {
	mode, dir := os.Getenv("PISTONARY_HELPER"), os.Getenv("PISTONARY_HELPER_DIR")
	switch mode {
	case "":
		return
	case "old":
		db, err := openSQLite(filepath.Join(dir, dbName), "&_pragma=journal_mode(WAL)")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
			t.Fatal(err)
		}
	default:
		release, err := lockData(dir, mode == "exclusive", 0)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}
	fmt.Println("bereit")
	bufio.NewReader(os.Stdin).ReadString('\n')
}

func otherProcess(t *testing.T, mode, dir string) (stop func()) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
	cmd.Env = append(os.Environ(), "PISTONARY_HELPER="+mode, "PISTONARY_HELPER_DIR="+dir)
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(out).ReadString('\n'); !strings.HasPrefix(line, "bereit") {
		t.Fatalf("zweiter Prozess: %q %v", line, err)
	}
	// Once: ein Test stoppt aus einem Timer, das Aufräumen aus der Test-Goroutine
	var once sync.Once
	stop = func() {
		once.Do(func() {
			in.Close()
			cmd.Wait()
		})
	}
	t.Cleanup(stop)
	return stop
}

func shortWait(t *testing.T) {
	old := lockWait
	lockWait = 300 * time.Millisecond
	t.Cleanup(func() { lockWait = old })
}

// userName zeigt, welcher Stand am Platz liegt.
func userName(t *testing.T, dir string) (name string) {
	t.Helper()
	db, err := openSQLite(filepath.Join(dir, dbName), "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.QueryRow(`SELECT name FROM users`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestPrepareWhileInUse(t *testing.T) {
	shortWait(t)
	base := prepare(t)
	for _, mode := range []string{"shared", "old"} {
		e := base.clone()
		stop := otherProcess(t, mode, e.dir)
		release, err := Prepare(e.dir)
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		release()
		stop()
		res := readRestoreResult(e.dir)
		if Pending(e.dir) || res == nil || res.OK || !strings.Contains(res.Message, "anderer Prozess") {
			t.Fatalf("%s: %+v", mode, res)
		}
		// Auch beim nächsten Start kommt nichts nach.
		if release, err = Prepare(e.dir); err != nil {
			t.Fatal(err)
		}
		release()
		check(t, e, "Alt")
	}
}

func TestPrepareWaitsForPreviousServer(t *testing.T) {
	e := prepare(t)
	stop := otherProcess(t, "shared", e.dir)
	time.AfterFunc(300*time.Millisecond, stop)
	release, err := Prepare(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	check(t, e, "Neu")
}

// Ist schon etwas verschoben, darf ein Start ohne die Sperre weder die Daten
// öffnen noch aufräumen.
func TestPrepareRefusesHalfAppliedWhileInUse(t *testing.T) {
	shortWait(t)
	e := prepare(t)
	if at := applyUntil(t, e.dir, 3); at == "" {
		t.Fatal("nicht abgebrochen")
	}
	stop := otherProcess(t, "shared", e.dir)
	if _, err := Prepare(e.dir); err == nil || !strings.Contains(err.Error(), "halb eingespielt") {
		t.Fatalf("Fehler: %v", err)
	}
	stop()
	release, err := Prepare(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	release()
	check(t, e, "Neu")
}

func TestExclusiveLockKeepsOthersOut(t *testing.T) {
	shortWait(t)
	e := newEnv(t, "Alt", "")
	e.write("restore/staged-cli/x", "Vorschau der Kommandozeile")
	stop := otherProcess(t, "exclusive", e.dir)
	if _, err := Prepare(e.dir); err == nil || !strings.Contains(err.Error(), "wiederhergestellt") {
		t.Fatalf("Serverstart: %v", err)
	}
	if _, err := Share(e.dir); err == nil {
		t.Fatal("Import neben einer Wiederherstellung")
	}
	if err := CLIBackup(context.Background(), e.dir, "", "v", &bytes.Buffer{}); err == nil {
		t.Fatal("Sicherung neben einer Wiederherstellung")
	}
	if !exists(filepath.Join(e.dir, "restore", "staged-cli", "x")) {
		t.Fatal("Vorschau gelöscht")
	}
	stop()
}

func TestCLIRestoreRefusesWhileInUse(t *testing.T) {
	shortWait(t)
	source := newEnv(t, "Neu", imgB).run()
	e := newEnv(t, "Alt", imgA)
	e.db.Close()
	for _, mode := range []string{"shared", "old"} {
		stop := otherProcess(t, mode, e.dir)
		err := CLIRestore(context.Background(), e.dir, "v", source, &bytes.Buffer{})
		stop()
		if err == nil || !strings.Contains(err.Error(), "in Benutzung") || Pending(e.dir) {
			t.Fatalf("%s: %v", mode, err)
		}
	}
	if name := userName(t, e.dir); name != "Alt" {
		t.Fatal(name)
	}
}
