package cars

import (
	"context"
	"database/sql"
)

// Write führt einen Schreibzugriff auf die Einträge eines Fahrzeugs in einer
// Transaktion aus und prüft den Zugriff darin erneut: Zwischen der ersten Prüfung
// und dem Schreiben kann eine Freigabe enden. fn darf nur tx benutzen (auch für
// Selectable), nie s.db; bestätigt wird nur, wenn fn ohne Fehler endet.
func (s *Store) Write(ctx context.Context, userID, carID int64, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := access(ctx, tx, userID, carID); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Selectable meldet, ob die Art an diesem Fahrzeug wählbar ist (Regeln in
// types.go). Aufruf in Write, bevor etwas geändert wird.
func Selectable(ctx context.Context, tx *sql.Tx, userID, carID, typeID int64) (bool, error) {
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM maintenance_types
		WHERE id = ?3 AND (user_id IS NULL OR user_id = ?2 OR id IN (`+UsedTypes+`)))`, carID, userID, typeID).Scan(&ok)
	return ok, err
}
