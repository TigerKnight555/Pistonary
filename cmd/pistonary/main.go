package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/selfupdate"
	"github.com/TigerKnight555/Pistonary/internal/server"
	"github.com/TigerKnight555/Pistonary/internal/storage"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
	"github.com/TigerKnight555/Pistonary/web"
)

// version wird beim Docker-Build per -ldflags gesetzt.
var version = "dev"

func main() {
	var err error
	if len(os.Args) > 1 && os.Args[1] == "import-v1" {
		err = runImportV1(os.Args[2:], os.Stdout)
	} else {
		err = run()
	}
	if err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

// run enthält die gesamte Programmlogik. Fehler werden zurückgegeben, damit
// die deferred Aufrufe (db.Close, stop) auch im Fehlerfall ausgeführt werden.
func run() error {
	cfg := config.FromEnv(os.Getenv)
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return fmt.Errorf("Datenverzeichnis %s: %w", cfg.DataDir, err)
	}
	db, err := storage.Open(filepath.Join(cfg.DataDir, "pistonary.db"))
	if err != nil {
		return fmt.Errorf("Datenbank: %w", err)
	}
	defer db.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := auth.NewStore(db.DB).PruneSessions(ctx); err != nil {
		log.Printf("abgelaufene Sessions aufräumen: %v", err)
	}

	if n, err := uploads.In(cfg.DataDir).Sweep(ctx, db.DB, time.Hour); err != nil {
		log.Printf("verwaiste Uploads aufräumen: %v", err)
	} else if n > 0 {
		log.Printf("%d verwaiste Upload-Datei(en) in den Papierkorb verschoben", n)
	}

	checker := selfupdate.NewChecker(cfg.UpdateRepo, cfg.GitHubToken, version)
	checker.APIBase = cfg.UpdateAPI
	updater := &selfupdate.Updater{
		Checker:   checker,
		SignalDir: cfg.SignalDir,
		Backup: func(name string) error {
			return db.BackupTo(filepath.Join(cfg.DataDir, "backups", name))
		},
		Now: time.Now,
	}
	go checker.Run(ctx, 6*time.Hour)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.New(server.Deps{DB: db, Config: cfg, Frontend: web.Dist(), Version: version, Updater: updater}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// done wird geschlossen, sobald srv.Shutdown abgeschlossen ist (laufende
	// Requests sind dann abgearbeitet oder die Frist ist abgelaufen).
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("Pistonary %s läuft auf %s (Daten: %s)", version, cfg.Addr, cfg.DataDir)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// ListenAndServe kehrt mit ErrServerClosed sofort zurück, während Shutdown
	// noch Requests abwartet. Erst danach darf die DB geschlossen werden.
	<-done
	return nil
}
