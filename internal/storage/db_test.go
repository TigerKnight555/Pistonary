package storage

import (
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestOpenAppliesMigrations(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='users'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("Tabelle users fehlt")
	}
	var fk int
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Fatal("foreign_keys ist nicht aktiv")
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var first int
	db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&first)
	db.Close()

	db, err = Open(path)
	if err != nil {
		t.Fatalf("zweites Öffnen: %v", err)
	}
	defer db.Close()
	var second int
	db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&second)
	if first == 0 || first != second {
		t.Fatalf("Migrationen: erst %d, dann %d", first, second)
	}
}

func openRaw(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "raw.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestMigrateRejectsDuplicateVersions(t *testing.T) {
	db := openRaw(t)
	fsys := fstest.MapFS{
		"m/0003_a.sql": {Data: []byte("CREATE TABLE a(id INTEGER);")},
		"m/0003_b.sql": {Data: []byte("CREATE TABLE b(id INTEGER);")},
	}
	err := db.migrateFS(fsys, "m")
	if err == nil || !strings.Contains(err.Error(), "doppelt") {
		t.Fatalf("Fehler 'doppelt' erwartet, bekam %v", err)
	}
}

func TestMigrateForeignKeysOffRebuild(t *testing.T) {
	db := openRaw(t)
	fsys := fstest.MapFS{
		"m/0100_setup.sql": {Data: []byte(`
CREATE TABLE parent(id INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE child(id INTEGER PRIMARY KEY, parent_id INTEGER NOT NULL REFERENCES parent(id) ON DELETE CASCADE);
INSERT INTO parent(id, name) VALUES(1, 'x');
INSERT INTO child(id, parent_id) VALUES(1, 1);`)},
		"m/0101_rebuild.sql": {Data: []byte(`-- pistonary:foreign-keys-off
CREATE TABLE parent_new(id INTEGER PRIMARY KEY, name TEXT NOT NULL, extra TEXT);
INSERT INTO parent_new(id, name) SELECT id, name FROM parent;
DROP TABLE parent;
ALTER TABLE parent_new RENAME TO parent;`)},
	}
	if err := db.migrateFS(fsys, "m"); err != nil {
		t.Fatal(err)
	}
	var n, fk int
	db.QueryRow(`SELECT COUNT(*) FROM child`).Scan(&n)
	if n != 1 {
		t.Fatalf("Kindzeile verloren: %d", n)
	}
	db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
	if fk != 1 {
		t.Fatal("foreign_keys nach Migration nicht wieder aktiv")
	}
}

func TestMigrateForeignKeyCheckFailureRollsBack(t *testing.T) {
	db := openRaw(t)
	fsys := fstest.MapFS{
		"m/0100_setup.sql": {Data: []byte(`
CREATE TABLE parent(id INTEGER PRIMARY KEY);
CREATE TABLE child(id INTEGER PRIMARY KEY, parent_id INTEGER NOT NULL REFERENCES parent(id));
INSERT INTO parent(id) VALUES(1);
INSERT INTO child(id, parent_id) VALUES(1, 1);`)},
		"m/0101_bad.sql": {Data: []byte("-- pistonary:foreign-keys-off\nDELETE FROM parent;")},
	}
	err := db.migrateFS(fsys, "m")
	if err == nil || !strings.Contains(err.Error(), "foreign_key_check") {
		t.Fatalf("foreign_key_check-Fehler erwartet, bekam %v", err)
	}
	var n, fk int
	db.QueryRow(`SELECT COUNT(*) FROM parent`).Scan(&n)
	if n != 1 {
		t.Fatal("Rollback fehlt")
	}
	db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
	if fk != 1 {
		t.Fatal("foreign_keys nach Fehler nicht wieder aktiv")
	}
}

func TestAdminMigrationPromotesOldestUser(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// Stand vor 0003 nachstellen: Spalte entfernen ist in SQLite umständlich,
	// daher Migration 0003 zurücknehmen und Benutzer ohne Admin anlegen.
	for _, q := range []string{
		`DELETE FROM schema_migrations WHERE version = 3`,
		`ALTER TABLE users DROP COLUMN is_admin`,
		`INSERT INTO users(name, email, password_hash) VALUES('A', 'a@example.org', 'x'), ('B', 'b@example.org', 'x')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT email, is_admin FROM users ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]int{}
	for rows.Next() {
		var email string
		var admin int
		if err := rows.Scan(&email, &admin); err != nil {
			t.Fatal(err)
		}
		got[email] = admin
	}
	if got["a@example.org"] != 1 || got["b@example.org"] != 0 {
		t.Fatalf("is_admin: %v", got)
	}
}

func TestBackupTo(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(filepath.Join(dir, "live.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO users(name, email, password_hash) VALUES('A', 'a@example.org', 'x')`); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "backups", "copy.db")
	if err := db.BackupTo(target); err != nil {
		t.Fatal(err)
	}
	if err := db.BackupTo(target); err == nil {
		t.Fatal("zweites Backup auf denselben Pfad muss fehlschlagen")
	}
	cp, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	var n int
	cp.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	if n != 1 {
		t.Fatalf("Backup enthält %d Benutzer", n)
	}
}
