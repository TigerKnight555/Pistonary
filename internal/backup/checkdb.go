package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/storage"
)

const sqliteHeader = "SQLite format 3\x00"

func isSQLite(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	header := make([]byte, len(sqliteHeader))
	_, err = io.ReadFull(f, header)
	return err == nil && string(header) == sqliteHeader
}

// checkDatabase prüft die entpackte Datenbank und entfernt Sitzungen.
func checkDatabase(ctx context.Context, path string) (Counts, error) {
	var c Counts
	if !isSQLite(path) {
		return c, invalid("Die Sicherung enthält keine SQLite-Datenbank.")
	}
	db, err := openSQLite(path, "&_pragma=journal_mode(DELETE)&_pragma=secure_delete(1)&_pragma=trusted_schema(0)")
	if err != nil {
		return c, err
	}
	defer db.Close()

	broken := invalid("Die Datenbank in der Sicherung ist beschädigt.")
	if err := integrityCheck(ctx, db); err != nil {
		log.Printf("Sicherung prüfen: %v", err)
		return c, broken
	}
	rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return c, broken
	}
	violated := rows.Next()
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || violated {
		return c, broken
	}
	if err := checkSchema(ctx, db); err != nil {
		return c, err
	}

	names, err := tables(ctx, db)
	if err != nil {
		return c, broken
	}
	schema, c, err := describe(ctx, db, names)
	if err != nil {
		return c, broken
	}
	// Vor Migration 0003 gab es keine Admins; sie ernennt den ältesten Benutzer.
	query := `SELECT COUNT(*) FROM users WHERE is_admin = 1`
	if schema < 3 {
		query = `SELECT COUNT(*) FROM users`
	}
	var admins int
	if err := db.QueryRowContext(ctx, query).Scan(&admins); err != nil {
		return c, broken
	}
	if admins == 0 {
		return c, invalid("Die Sicherung enthält keinen Administrator.")
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM sessions`); err != nil {
		return c, broken
	}
	return c, db.Close()
}

// checkSchema vergleicht den Aufbau mit dem einer frischen Datenbank auf
// demselben Migrationsstand: nichts darf fehlen, nichts dazugekommen sein (etwa
// ein Trigger).
func checkSchema(ctx context.Context, db *sql.DB) error {
	have, err := storage.Objects(ctx, db)
	if err != nil {
		return err
	}
	const migrationsTable = "table schema_migrations"
	empty, _, err := storage.SchemaAt(ctx, 0)
	if err != nil {
		return err
	}
	// Erst wenn das eine echte Tabelle ist, wird sie gelesen.
	if have[migrationsTable] != empty[migrationsTable] {
		return missingTable("schema_migrations")
	}
	versions, err := storage.Versions(ctx, db)
	if err != nil {
		return err
	}
	last := 0
	if len(versions) > 0 {
		last = versions[len(versions)-1]
	}
	if last > storage.LatestVersion() {
		return errNewer
	}
	want, applied, err := storage.SchemaAt(ctx, last)
	if err != nil {
		return err
	}
	if !slices.Equal(versions, applied) {
		return invalid("In der Datenbank der Sicherung fehlen einzelne Migrationen.")
	}
	for key := range want {
		if table, ok := strings.CutPrefix(key, "table "); ok && have[key] == "" {
			return missingTable(table)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(want)) {
		if have[key] != want[key] {
			return foreignSchema(key)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(have)) {
		if _, ok := want[key]; !ok {
			return foreignSchema(key)
		}
	}
	return nil
}

func missingTable(name string) error {
	return invalid(fmt.Sprintf("In der Datenbank der Sicherung fehlt die Tabelle %q.", name))
}

func foreignSchema(object string) error {
	return invalid(fmt.Sprintf("Die Datenbank der Sicherung ist anders aufgebaut als erwartet (%s).", object))
}
