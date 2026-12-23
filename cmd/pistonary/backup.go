package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/TigerKnight555/Pistonary/internal/backup"
	"github.com/TigerKnight555/Pistonary/internal/config"
)

// runBackup führt `pistonary backup` aus.
func runBackup(args []string, out io.Writer) error {
	if len(args) != 0 {
		return errors.New("Aufruf: pistonary backup")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg := config.FromEnv(os.Getenv)
	return backup.CLIBackup(ctx, cfg.DataDir, cfg.BackupDir, version, out)
}

// runRestore führt `pistonary restore <zip>` aus (Server muss gestoppt sein).
func runRestore(args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("Aufruf: pistonary restore <sicherung.zip>")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg := config.FromEnv(os.Getenv)
	return backup.CLIRestore(ctx, cfg.DataDir, version, args[0], out)
}
