package storage

import (
	"context"
	"database/sql"
	"strings"
)

// Objects liefert den Aufbau einer Datenbank: "<Art> <Name>" (z. B. "table
// cars") auf vereinheitlichtes SQL. Statistiktabellen von ANALYZE zählen nicht.
func Objects(ctx context.Context, db *sql.DB) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT type, name, tbl_name, COALESCE(sql, '') FROM sqlite_master
		WHERE name NOT GLOB 'sqlite_stat[0-9]'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var kind, name, table, body string
		if err := rows.Scan(&kind, &name, &table, &body); err != nil {
			return nil, err
		}
		out[kind+" "+name] = table + ": " + normalizeSQL(body)
	}
	return out, rows.Err()
}

// SchemaAt liefert den Aufbau einer frischen Datenbank auf dem Stand version und
// die dabei angewendeten Migrationsnummern.
func SchemaAt(ctx context.Context, version int) (objects map[string]string, applied []int, err error) {
	sqldb, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, nil, err
	}
	defer sqldb.Close()
	sqldb.SetMaxOpenConns(1) // jede Verbindung hätte ihre eigene Datenbank
	if err := (&DB{sqldb}).migrateTo(migrations, "migrations", version); err != nil {
		return nil, nil, err
	}
	if applied, err = Versions(ctx, sqldb); err != nil {
		return nil, nil, err
	}
	objects, err = Objects(ctx, sqldb)
	return objects, applied, err
}

// Versions liefert die eingespielten Migrationsnummern, aufsteigend.
func Versions(ctx context.Context, db *sql.DB) ([]int, error) {
	rows, err := db.QueryContext(ctx, `SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// normalizeSQL entfernt Kommentare und fasst Leerraum zusammen; Text in
// Anführungszeichen bleibt, wie er ist.
func normalizeSQL(s string) string {
	var b strings.Builder
	space := false
	for i := 0; i < len(s); {
		skip := 0
		switch {
		case strings.HasPrefix(s[i:], "--"):
			if skip = strings.IndexByte(s[i:], '\n'); skip < 0 {
				skip = len(s) - i
			}
		case strings.HasPrefix(s[i:], "/*"):
			if skip = strings.Index(s[i+2:], "*/") + 4; skip < 4 {
				skip = len(s) - i
			}
		case strings.IndexByte(" \t\r\n\f", s[i]) >= 0:
			skip = 1
		}
		if skip > 0 {
			i, space = i+skip, true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		n := 1
		if end := strings.IndexByte("'\"`[", s[i]); end >= 0 {
			if n = strings.IndexByte(s[i+1:], "'\"`]"[end]) + 2; n < 2 {
				n = len(s) - i
			}
		}
		b.WriteString(s[i : i+n])
		i += n
	}
	return b.String()
}
