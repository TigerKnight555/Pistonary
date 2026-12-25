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
	"sync/atomic"
	"syscall"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/backup"
	"github.com/TigerKnight555/Pistonary/internal/config"
	"github.com/TigerKnight555/Pistonary/internal/mail"
	"github.com/TigerKnight555/Pistonary/internal/remind"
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
	command := ""
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	switch command {
	case "import-v1":
		err = runImportV1(os.Args[2:], os.Stdout)
	case "backup":
		err = runBackup(os.Args[2:], os.Stdout)
	case "restore":
		err = runRestore(os.Args[2:], os.Stdout)
	case "reset-password":
		err = runResetPassword(os.Args[2:], os.Stdin, os.Stdout)
	default:
		err = run()
	}
	if errors.Is(err, errRestart) {
		log.Print(err)
		os.Exit(restartCode)
	}
	if err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

// restartCode: Der Server beendet sich für eine Wiederherstellung. Docker startet
// ihn mit "restart: unless-stopped" neu; ohne Aufsicht (lokale Entwicklung) muss
// er von Hand gestartet werden.
const restartCode = 3

var errRestart = errors.New("Neustart für die Wiederherstellung (ohne Docker bitte von Hand neu starten)")

// run enthält die gesamte Programmlogik. Fehler werden zurückgegeben, damit
// die deferred Aufrufe (db.Close, stop) auch im Fehlerfall ausgeführt werden.
func run() error {
	cfg := config.FromEnv(os.Getenv)
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return fmt.Errorf("Datenverzeichnis %s: %w", cfg.DataDir, err)
	}
	// Vor dem Öffnen der Datenbank: eine bestätigte Wiederherstellung einspielen
	// und anmelden, dass dieser Prozess die Daten benutzt.
	release, err := backup.Prepare(cfg.DataDir)
	if err != nil {
		return fmt.Errorf("Wiederherstellung: %w", err)
	}
	defer release()
	db, err := storage.Open(filepath.Join(cfg.DataDir, "pistonary.db"))
	if err != nil {
		return fmt.Errorf("Datenbank: %w", err)
	}
	defer db.Close()

	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, shutdown := context.WithCancel(signals)
	defer shutdown()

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

	backups := backup.New(ctx, db.DB, cfg.DataDir, cfg.BackupDir, version)
	var restart atomic.Bool
	backups.Restart = func() {
		restart.Store(true)
		shutdown()
	}
	scheduled := make(chan struct{})
	go func() {
		defer close(scheduled)
		backups.Schedule(ctx)
	}()
	// Vor db.Close auf Zeitplan und laufende Sicherung warten.
	defer func() {
		shutdown()
		<-scheduled
		backups.Wait()
	}()

	reminders := remind.New(db.DB, remind.Options{})
	reminders.Backup = backups.Health
	mails := mail.New(db.DB, nil)
	reminders.Mail = mails
	reminding := make(chan struct{})
	go func() {
		defer close(reminding)
		reminders.Run(ctx)
	}()
	// Vor db.Close auf einen laufenden Versand warten.
	defer func() {
		shutdown()
		<-reminding
	}()

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.New(server.Deps{DB: db, Config: cfg, Frontend: web.Dist(), Version: version, Updater: updater, Backup: backups, Reminders: reminders, Mail: mails}),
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
	if restart.Load() {
		return errRestart
	}
	return nil
}
