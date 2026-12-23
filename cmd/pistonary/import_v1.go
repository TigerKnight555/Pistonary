package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/backup"
	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/importv1"
	"github.com/TigerKnight555/Pistonary/internal/storage"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

// runImportV1 führt `pistonary import-v1 [--dry-run] <v1.sqlite>` aus.
func runImportV1(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("import-v1", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "nur anzeigen, was übernommen würde")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("Aufruf: pistonary import-v1 [--dry-run] <v1.sqlite>")
	}
	cfg := config.FromEnv(os.Getenv)
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return fmt.Errorf("Datenverzeichnis %s: %w", cfg.DataDir, err)
	}
	release, err := backup.Share(cfg.DataDir)
	if err != nil {
		return err
	}
	defer release()
	if backup.Pending(cfg.DataDir) {
		return errors.New("eine Wiederherstellung steht an; zuerst den Server starten")
	}
	db, err := storage.Open(filepath.Join(cfg.DataDir, "pistonary.db"))
	if err != nil {
		return fmt.Errorf("Datenbank: %w", err)
	}
	defer db.Close()

	if !*dryRun {
		backup := filepath.Join(cfg.DataDir, "backups", "pre-import-v1-"+time.Now().UTC().Format("20060102-150405.000")+".db")
		if err := db.BackupTo(backup); err != nil {
			return fmt.Errorf("Backup vor dem Import: %w", err)
		}
		fmt.Fprintf(out, "Backup: %s\n", backup)
	}
	rep, err := importv1.Run(context.Background(), db.DB, uploads.In(cfg.DataDir), fs.Arg(0), *dryRun)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Benutzer: %d angelegt, %d bestehenden Konten zugeordnet\n", rep.UsersCreated, rep.UsersLinked)
	fmt.Fprintf(out, "Fahrzeuge: %d übernommen, %d übersprungen\n", rep.CarsImported, rep.CarsSkipped)
	fmt.Fprintf(out, "Tankungen: %d übernommen, %d übersprungen\n", rep.RefuelingsImported, rep.RefuelingsSkipped)
	fmt.Fprintf(out, "Wartungen: %d übernommen, %d übersprungen\n", rep.VisitsImported, rep.VisitsSkipped)
	fmt.Fprintf(out, "Ereignisse: %d übernommen, %d übersprungen\n", rep.EventsImported, rep.EventsSkipped)
	fmt.Fprintf(out, "Sonstige Kosten: %d übernommen, %d übersprungen\n", rep.ExpensesImported, rep.ExpensesSkipped)
	fmt.Fprintf(out, "Bilder: %d übernommen, %d übersprungen\n", rep.ImagesImported, rep.ImagesSkipped)
	fmt.Fprintf(out, "FIN/Farbe: bei %d Fahrzeugen ergänzt\n", rep.CarInfoImported)
	for _, w := range rep.Warnings {
		fmt.Fprintf(out, "Warnung: %s\n", w)
	}
	if *dryRun {
		fmt.Fprintln(out, "Probelauf – nichts geschrieben.")
	}
	return nil
}
