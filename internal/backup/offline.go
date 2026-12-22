package backup

// Befehle für die Kommandozeile im Container, auch wenn der Server nicht startet.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// inUse prüft mit einer exklusiven Sperre, ob ein anderer Prozess die Datenbank
// offen hat. Andere Fehler (etwa eine beschädigte Datei) zählen nicht: Genau
// dann soll wiederhergestellt werden können.
func inUse(ctx context.Context, path string) (bool, error) {
	if !exists(path) {
		return false, nil
	}
	db, err := openSQLite(path, "&_pragma=locking_mode(EXCLUSIVE)&_pragma=busy_timeout(0)")
	if err != nil {
		return false, err
	}
	defer db.Close()
	_, err = db.ExecContext(ctx, `BEGIN EXCLUSIVE; COMMIT`)
	if err != nil {
		msg := err.Error()
		return strings.Contains(msg, "SQLITE_BUSY") || strings.Contains(msg, "locked"), nil
	}
	return false, nil
}

// CLIBackup legt eine Sicherung an; der Server darf dabei laufen.
func CLIBackup(ctx context.Context, dataDir, secondDir, version string, out io.Writer) error {
	if Pending(dataDir) {
		return errors.New("eine Wiederherstellung steht an; zuerst den Server starten")
	}
	source := filepath.Join(dataDir, dbName)
	if !exists(source) {
		return fmt.Errorf("keine Datenbank unter %s", source)
	}
	db, err := openSQLite(source, "")
	if err != nil {
		return err
	}
	defer db.Close()
	s := New(ctx, db, dataDir, secondDir, version)
	res, err := s.backup(ctx)
	// Die Datei zählt: Fehlt nur der Eintrag im Status, ist sie trotzdem da.
	if err != nil && !(errors.Is(err, errNotRecorded) && res.Error == "") {
		return err
	}
	fmt.Fprintf(out, "Sicherung: %s\n", filepath.Join(s.Dir(), res.File))
	if res.Warning != "" {
		fmt.Fprintf(out, "Warnung: %s\n", res.Warning)
	}
	if res.SecondError != "" {
		fmt.Fprintf(out, "Warnung: zweites Ziel: %s\n", res.SecondError)
	}
	return nil
}

// CLIRestore stellt bei gestopptem Server wieder her: dieselbe Prüfung, dieselbe
// Sicherung des jetzigen Stands und dasselbe Einspielen wie über die Oberfläche.
func CLIRestore(ctx context.Context, dataDir, version, zipPath string, out io.Writer) error {
	source := filepath.Join(dataDir, dbName)
	busy, err := inUse(ctx, source)
	if err != nil {
		return err
	}
	if busy {
		return errors.New("die Datenbank ist in Benutzung. Bitte zuerst den Server stoppen (docker compose stop)")
	}
	if err := ApplyPending(dataDir); err != nil {
		return err
	}
	s := &Service{DataDir: dataDir, Version: version, Now: time.Now, Location: time.Local}
	st, err := s.CheckFile(ctx, zipPath)
	if err != nil {
		return err
	}
	p := st.Preview
	fmt.Fprintf(out, "Sicherung vom %s (%s): %d Benutzer, %d Fahrzeuge, %d Tankungen, %d Wartungen, %d Bilder\n",
		p.CreatedAt.In(time.Local).Format("02.01.2006 15:04"), p.AppVersion,
		p.Counts.Users, p.Counts.Cars, p.Counts.Refuelings, p.Counts.Maintenance, p.Counts.Images)

	if err := secureCurrent(ctx, s, out); err != nil {
		s.discard()
		return err
	}
	if err := writeMarker(dataDir, marker{Staged: filepath.Base(s.staged.dir)}); err != nil {
		return err
	}
	if err := ApplyPending(dataDir); err != nil {
		return err
	}
	if res := readRestoreResult(dataDir); res == nil || !res.OK {
		return errors.New("Wiederherstellung fehlgeschlagen, der bisherige Stand wurde behalten")
	}
	fmt.Fprintln(out, "Wiederhergestellt. Jetzt den Server starten (docker compose start).")
	return nil
}

// secureCurrent sichert den jetzigen Stand. Ist die Datenbank nicht mehr
// lesbar, werden Datenbankdateien und Bilder unverändert kopiert.
func secureCurrent(ctx context.Context, s *Service, out io.Writer) error {
	var cause error
	if exists(filepath.Join(s.DataDir, dbName)) {
		c, err := create(ctx, createOpts{dataDir: s.DataDir, dir: s.Dir(), prefix: prefixPreRestore, version: s.Version, now: s.now()})
		if err == nil {
			prune(s.Dir(), preRestoreName, keepSafety)
			fmt.Fprintf(out, "Jetziger Stand gesichert: %s\n", c.name)
			return nil
		}
		var ve apperr.ValidationError
		if ctx.Err() != nil || (errors.As(err, &ve) && strings.HasPrefix(ve.Msg, errNoSpace)) {
			return err
		}
		cause = err
	}
	dir, err := keepRaw(ctx, s.DataDir, s.now())
	if err != nil {
		return errors.Join(cause, err)
	}
	if dir != "" {
		fmt.Fprintf(out, "Warnung: Der jetzige Stand ließ sich nicht normal sichern (%v). Die Dateien wurden nach %s kopiert.\n", cause, dir)
	}
	return nil
}

// keepRaw kopiert Datenbankdateien und Bilder nach backups/rettung-<Zeit>. Ohne
// etwas zu kopieren liefert es "".
func keepRaw(ctx context.Context, dataDir string, now time.Time) (string, error) {
	var files []string // relativ zum Datenverzeichnis
	for _, name := range []string{dbName, dbName + "-wal"} {
		if exists(filepath.Join(dataDir, name)) {
			files = append(files, name)
		}
	}
	images, err := os.ReadDir(filepath.Join(dataDir, "uploads"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	for _, e := range images {
		if e.Type().IsRegular() {
			files = append(files, filepath.Join("uploads", e.Name()))
		}
	}
	if len(files) == 0 {
		return "", nil
	}
	dir := filepath.Join(dataDir, "backups", "rettung-"+now.Format(stampLayout))
	if err := os.MkdirAll(filepath.Join(dir, "uploads"), 0o700); err != nil {
		return "", err
	}
	for _, name := range files {
		to := filepath.Join(dir, name)
		if err := copyTo(ctx, filepath.Join(dataDir, name), filepath.Dir(to), filepath.Base(to)); err != nil {
			return "", err
		}
	}
	return dir, nil
}
