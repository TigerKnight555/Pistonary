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
// offen hat (auch eine ältere Version, die pistonary.lock nicht kennt). Andere
// Fehler (etwa eine beschädigte Datei) zählen nicht: Genau dann soll
// wiederhergestellt werden können.
func inUse(ctx context.Context, path string) bool {
	if !exists(path) {
		return false
	}
	db, err := openSQLite(path, "&_pragma=locking_mode(EXCLUSIVE)&_pragma=busy_timeout(0)")
	if err != nil {
		return false
	}
	defer db.Close()
	if _, err = db.ExecContext(ctx, `BEGIN EXCLUSIVE; COMMIT`); err != nil {
		return strings.Contains(err.Error(), "SQLITE_BUSY") || strings.Contains(err.Error(), "locked")
	}
	return false
}

// CLIBackup legt eine Sicherung an; der Server darf dabei laufen.
func CLIBackup(ctx context.Context, dataDir, secondDir, version string, out io.Writer) error {
	source := filepath.Join(dataDir, dbName)
	if !exists(source) && !Pending(dataDir) {
		return fmt.Errorf("keine Datenbank unter %s", source)
	}
	release, err := Share(dataDir)
	if err != nil {
		return err
	}
	defer release()
	if Pending(dataDir) {
		return errors.New("eine Wiederherstellung steht an; zuerst den Server starten")
	}
	db, err := openSQLite(source, "")
	if err != nil {
		return err
	}
	defer db.Close()
	s := New(ctx, db, dataDir, secondDir, version)
	res, second, err := s.backup(ctx)
	// Die Datei zählt: Fehlt nur der Eintrag im Status, ist sie trotzdem da.
	if err != nil && !(errors.Is(err, errNotRecorded) && res.Error == "") {
		return err
	}
	fmt.Fprintf(out, "Sicherung: %s\n", filepath.Join(s.Dir(), res.File))
	if res.Warning != "" {
		fmt.Fprintf(out, "Warnung: %s\n", res.Warning)
	}
	if second != "" {
		fmt.Fprintf(out, "Warnung: zweites Ziel: %s\n", second)
	}
	return nil
}

// CLIRestore stellt bei gestopptem Server wieder her: dieselbe Prüfung (ohne
// Größengrenzen), dieselbe Sicherung des jetzigen Stands und dasselbe Einspielen
// wie über die Oberfläche. Neben Sicherungen nimmt es auch reine Datenbankkopien
// (pre-update-*.db, pre-import-v1-*.db); dann bleiben die Bilder, wie sie sind.
func CLIRestore(ctx context.Context, dataDir, version, path string, out io.Writer) error {
	release, err := lockData(dataDir, true, min(lockWait, 3*time.Second))
	switch {
	case errors.Is(err, errNoLocking):
		// Dann schützt nur noch die Prüfung der Datenbank selbst.
		fmt.Fprintf(out, "Warnung: %v. Bitte sicherstellen, dass kein Pistonary läuft.\n", err)
		release, err = func() {}, nil
	case err != nil && !errors.Is(err, errLocked):
		return fmt.Errorf("Sperrdatei: %w", err)
	}
	if err != nil || inUse(ctx, filepath.Join(dataDir, dbName)) {
		if err == nil {
			release()
		}
		return errors.New("die Datenbank ist in Benutzung. Bitte zuerst den Server stoppen (docker compose stop)")
	}
	defer release()

	if err := settlePending(dataDir); err != nil {
		return err
	}
	s := &Service{DataDir: dataDir, Version: version, Now: time.Now, Location: time.Local}
	onlyDB := isSQLite(path)
	st, err := s.stage(onlyDB, func(dir string) (Preview, error) {
		if onlyDB {
			return unpackDB(ctx, path, dir)
		}
		return unpack(ctx, path, dir, noLimits, true)
	})
	if err != nil {
		return err
	}
	defer s.discard()
	p := st.Preview
	fmt.Fprintf(out, "Sicherung vom %s (%s): %d Benutzer, %d Fahrzeuge, %d Tankungen, %d Wartungen, %d Bilder\n",
		p.CreatedAt.In(time.Local).Format("02.01.2006 15:04"), p.AppVersion,
		p.Counts.Users, p.Counts.Cars, p.Counts.Refuelings, p.Counts.Maintenance, p.Counts.Images)
	if onlyDB {
		fmt.Fprintln(out, "Reine Datenbankkopie: Die vorhandenen Bilder bleiben unverändert.")
	}

	m, err := secureCurrent(ctx, s, out)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.schedule(m); err != nil {
		return err
	}
	s.staged = nil // gehört ab jetzt dem Marker
	if err := ApplyPending(dataDir); err != nil {
		return err
	}
	res := readRestoreResult(dataDir)
	if res != nil && !res.OK {
		return errors.New(res.Message)
	}
	if res == nil { // nicht gespeichert, etwa weil die Platte voll ist
		return errors.New("der Ausgang der Wiederherstellung ist nicht gespeichert; Einzelheiten stehen in den Meldungen darüber")
	}
	fmt.Fprintln(out, res.Message, "Jetzt den Server starten (docker compose start).")
	return nil
}

// settlePending beendet eine abgebrochene Wiederherstellung. Eine nur bestätigte
// verfällt: Der Befehl nennt ausdrücklich eine andere Datei.
func settlePending(dataDir string) error {
	m, err := readMarker(dataDir)
	if err != nil {
		return err
	}
	if m != nil && m.Phase == phaseStart {
		newApplier(dataDir, *m).giveUp("Sie wurde durch eine andere Wiederherstellung ersetzt.")
		return nil
	}
	return ApplyPending(dataDir)
}

// unpackDB legt eine reine Datenbankkopie bereit, samt -wal, falls vorhanden.
func unpackDB(ctx context.Context, path, dir string) (Preview, error) {
	var p Preview
	info, err := os.Stat(path)
	if err != nil {
		return p, err
	}
	for _, suffix := range []string{"", "-wal"} {
		if suffix != "" && !exists(path+suffix) {
			continue
		}
		if err := copyTo(ctx, path+suffix, dir, dbName+suffix, func() {}); err != nil {
			return p, err
		}
	}
	db := filepath.Join(dir, dbName)
	counts, err := checkDatabase(ctx, db)
	if err != nil {
		return p, err
	}
	conn, err := openSQLite(db, "")
	if err != nil {
		return p, err
	}
	defer conn.Close()
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'attachments'`).Scan(&counts.Images); err != nil {
		return p, err
	}
	if counts.Images > 0 {
		if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM attachments`).Scan(&counts.Images); err != nil {
			return p, err
		}
	}
	return Preview{CreatedAt: info.ModTime(), AppVersion: "Datenbankkopie", Counts: counts}, conn.Close()
}

// secureCurrent sichert den jetzigen Stand. Ist die Datenbank nicht mehr
// lesbar, werden Datenbankdateien und Bilder unverändert kopiert.
func secureCurrent(ctx context.Context, s *Service, out io.Writer) (marker, error) {
	var cause error
	if source := filepath.Join(s.DataDir, dbName); exists(source) {
		db, err := openSQLite(source, "")
		if err != nil {
			return marker{}, err
		}
		s.store = store{db}
		m, err := s.secure(ctx)
		if e := db.Close(); err == nil {
			err = e
		}
		if err == nil {
			fmt.Fprintf(out, "Jetziger Stand gesichert: %s\n", m.Safety)
			if m.Note != "" {
				fmt.Fprintf(out, "Warnung: %s\n", m.Note)
			}
			return m, nil
		}
		var ve apperr.ValidationError
		if ctx.Err() != nil || (errors.As(err, &ve) && strings.HasPrefix(ve.Msg, errNoSpace)) {
			return m, err
		}
		cause = err
	}
	dir, err := keepRaw(ctx, s.DataDir, s.now())
	if err != nil {
		return marker{}, errors.Join(cause, err)
	}
	switch {
	case dir == "":
		return marker{}, nil
	case cause != nil:
		fmt.Fprintf(out, "Warnung: Der jetzige Stand ließ sich nicht normal sichern (%v). Die Dateien wurden nach %s kopiert.\n", cause, dir)
	default:
		fmt.Fprintf(out, "Es gab keine Datenbank. Die vorhandenen Dateien wurden nach %s kopiert.\n", dir)
	}
	return marker{Safety: filepath.Base(dir)}, nil
}

// keepRaw kopiert Datenbankdateien und Bilder samt Papierkorb nach
// backups/rettung-<Zeit>. Ohne etwas zu kopieren liefert es "".
func keepRaw(ctx context.Context, dataDir string, now time.Time) (dir string, err error) {
	trash := filepath.Join(uploadsDir, ".trash")
	var files []string // relativ zum Datenverzeichnis
	for _, name := range []string{dbName, dbName + "-wal"} {
		if exists(filepath.Join(dataDir, name)) {
			files = append(files, name)
		}
	}
	for _, sub := range []string{uploadsDir, trash} {
		entries, err := os.ReadDir(filepath.Join(dataDir, sub))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		for _, e := range entries {
			if e.Type().IsRegular() {
				files = append(files, filepath.Join(sub, e.Name()))
			}
		}
	}
	if len(files) == 0 {
		return "", nil
	}
	backups := filepath.Join(dataDir, "backups")
	if err := os.MkdirAll(backups, 0o750); err != nil {
		return "", err
	}
	dir = filepath.Join(backups, "rettung-"+now.Format(stampLayout))
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir) // eine halbe Kopie belegt nur Platz
		}
	}()
	if err := os.MkdirAll(filepath.Join(dir, trash), 0o700); err != nil {
		return "", err
	}
	for _, name := range files {
		to := filepath.Join(dir, name)
		if err := copyTo(ctx, filepath.Join(dataDir, name), filepath.Dir(to), filepath.Base(to), func() {}); err != nil {
			return "", err
		}
	}
	// copyTo sichert den Ordner jeder Datei; hier kommen die Ordner selbst dazu.
	for _, d := range []string{filepath.Join(dir, uploadsDir), dir, backups} {
		if err := syncDir(d); err != nil {
			return "", err
		}
	}
	return dir, nil
}
