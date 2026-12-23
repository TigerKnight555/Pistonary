package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/backup"
	"github.com/TigerKnight555/Pistonary/internal/config"
)

// runResetPassword führt `pistonary reset-password <e-mail>` aus, auch bei
// laufendem Server. Das Passwort kommt von der Standardeingabe: als Argument
// stünde es in der Prozessliste und im Verlauf der Shell.
func runResetPassword(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("Aufruf: pistonary reset-password <e-mail> (das neue Passwort wird danach abgefragt)")
	}
	dataDir := config.FromEnv(os.Getenv).DataDir
	source := filepath.Join(dataDir, "pistonary.db")
	if _, err := os.Stat(source); err != nil {
		return fmt.Errorf("keine Datenbank unter %s: %w", source, err)
	}
	release, err := backup.Share(dataDir)
	if err != nil {
		return err
	}
	defer release()
	if backup.Pending(dataDir) {
		return errors.New("eine Wiederherstellung steht an; zuerst den Server starten")
	}

	fmt.Fprintln(out, "Neues Passwort eingeben (die Eingabe ist sichtbar):")
	line, err := bufio.NewReader(io.LimitReader(in, 1024)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	// Nur Zeilenende und BOM (PowerShell) fallen weg; Leerzeichen gehören dazu.
	password := strings.TrimRight(strings.TrimPrefix(line, "\ufeff"), "\r\n")

	// Ohne Migrationen: das Schema ändert nur der Server.
	db, err := sql.Open("sqlite", source+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer db.Close()
	err = auth.NewStore(db).ResetPassword(context.Background(), args[0], password)
	if errors.Is(err, apperr.ErrNotFound) {
		return errors.New("kein Konto mit dieser E-Mail")
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Passwort gesetzt. Alle Sitzungen wurden beendet; bei der nächsten Anmeldung muss es geändert werden.")
	return nil
}
