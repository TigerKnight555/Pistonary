package selfupdate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

func newTestUpdater(t *testing.T, current string) (*Updater, *[]string) {
	c := newTestChecker(fakeGitHub(t, 200, releasesJSON), current)
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	var backups []string
	u := &Updater{
		Checker:   c,
		SignalDir: t.TempDir(),
		Backup:    func(name string) error { backups = append(backups, name); return nil },
		Now:       func() time.Time { return time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC) },
	}
	return u, &backups
}

func TestApplyWritesSignalAfterBackup(t *testing.T) {
	u, backups := newTestUpdater(t, "v2.0.0")
	if !u.Enabled() {
		t.Fatal("beschreibbarer Signal-Ordner gilt nicht als eingerichtet")
	}
	if err := u.Apply("v2.1.0"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(u.SignalDir, "selfupdate.request"))
	if err != nil || string(b) != "v2.1.0\n" {
		t.Fatalf("Signaldatei: %q, %v", b, err)
	}
	if len(*backups) != 1 || (*backups)[0] != "pre-update-v2.0.0-v2.1.0-20261205-080000.db" {
		t.Fatalf("Backups: %v", *backups)
	}
	if s := u.Status(); s.Pending != "v2.1.0" || !s.Enabled {
		t.Fatalf("Status: %+v", s)
	}
}

func TestApplyRejectsTagsNotOffered(t *testing.T) {
	u, backups := newTestUpdater(t, "v2.0.0")
	for _, tag := range []string{"v2.0.0", "v3.0.0", "v2.2.0-rc1", "v1-legacy", "v2.1.0;reboot"} {
		var ve apperr.ValidationError
		if err := u.Apply(tag); !errors.As(err, &ve) {
			t.Errorf("%q: erwartet ValidationError, bekommen %v", tag, err)
		}
	}
	if len(*backups) != 0 {
		t.Fatalf("Backup trotz Ablehnung: %v", *backups)
	}
	if _, err := os.Stat(filepath.Join(u.SignalDir, "selfupdate.request")); !os.IsNotExist(err) {
		t.Fatal("Signaldatei trotz Ablehnung geschrieben")
	}
}

func TestApplyNotConfigured(t *testing.T) {
	u, _ := newTestUpdater(t, "v2.0.0")
	u.SignalDir = ""
	if u.Enabled() || !errors.Is(u.Apply("v2.1.0"), ErrNotConfigured) {
		t.Fatal("ohne Signal-Ordner muss ErrNotConfigured kommen")
	}
}

func TestApplyStopsWhenBackupFails(t *testing.T) {
	u, _ := newTestUpdater(t, "v2.0.0")
	u.Backup = func(string) error { return errors.New("Platte voll") }
	if err := u.Apply("v2.1.0"); err == nil {
		t.Fatal("Fehler erwartet")
	}
	if _, err := os.Stat(filepath.Join(u.SignalDir, "selfupdate.request")); !os.IsNotExist(err) {
		t.Fatal("Signaldatei trotz fehlgeschlagenem Backup")
	}
}

func TestApplyTwiceIsRejected(t *testing.T) {
	u, backups := newTestUpdater(t, "v2.0.0")
	if err := u.Apply("v2.1.0"); err != nil {
		t.Fatal(err)
	}
	var ve apperr.ValidationError
	if err := u.Apply("v2.1.0"); !errors.As(err, &ve) {
		t.Fatalf("erwartet ValidationError, bekommen %v", err)
	}
	if len(*backups) != 1 {
		t.Fatalf("zweites Backup trotz laufender Anforderung: %v", *backups)
	}
}

func TestApplyBackupErrorIsWrapped(t *testing.T) {
	u, _ := newTestUpdater(t, "v2.0.0")
	u.Backup = func(string) error { return errors.New("Platte voll") }
	if err := u.Apply("v2.1.0"); !errors.Is(err, ErrBackupFailed) {
		t.Fatalf("erwartet ErrBackupFailed, bekommen %v", err)
	}
}

func TestPendingExpires(t *testing.T) {
	u, _ := newTestUpdater(t, "v2.0.0")
	now := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	u.Now = func() time.Time { return now }
	if err := u.Apply("v2.1.0"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(46 * time.Minute)
	if s := u.Status(); s.Pending != "" {
		t.Fatalf("Anforderung sollte abgelaufen sein: %+v", s)
	}
	if err := u.Apply("v2.1.0"); err != nil {
		t.Fatalf("erneuter Versuch nach Ablauf: %v", err)
	}
}
