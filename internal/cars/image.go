package cars

import (
	"context"
	"database/sql"
	"errors"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// requireOwner: Stammdaten, Bild, FIN-Daten, Typenschild-Fotos, Freigaben und
// das Löschen bleiben dem Besitzer.
func (s *Store) requireOwner(ctx context.Context, userID, carID int64) error {
	role, err := s.Access(ctx, userID, carID)
	if err != nil {
		return err
	}
	if role != RoleOwner {
		return apperr.ErrForbidden
	}
	return nil
}

// SetImage speichert das bereits verarbeitete JPEG als Fahrzeugbild. Erst wird
// die Datei geschrieben, dann der Datensatz; die alte Datei verschwindet erst
// nach dem Commit.
func (s *Store) SetImage(ctx context.Context, userID, carID int64, jpeg []byte) (Car, error) {
	if err := s.requireOwner(ctx, userID, carID); err != nil {
		return Car{}, err
	}
	name, err := s.Files.Write(jpeg)
	if err != nil {
		return Car{}, err
	}
	old, err := s.replaceImage(ctx, carID, name, len(jpeg))
	if err != nil {
		s.Files.Remove(name)
		return Car{}, err
	}
	s.Files.Remove(old...)
	return s.Get(ctx, userID, carID)
}

func (s *Store) replaceImage(ctx context.Context, carID int64, name string, size int) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var id int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM cars WHERE id = ?`, carID).Scan(&id); errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.ErrNotFound // inzwischen gelöscht
	} else if err != nil {
		return nil, err
	}
	old, err := dropImage(ctx, tx, carID)
	if err != nil {
		return nil, err
	}
	if err := rememberImageDecision(ctx, tx, carID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO attachments(car_id, kind, file_name, content_type, size_bytes)
		VALUES(?, 'car_image', ?, 'image/jpeg', ?)`, carID, name, size); err != nil {
		return nil, err
	}
	return old, tx.Commit()
}

// dropImage löscht den Datensatz des Fahrzeugbilds und nennt dessen Datei.
func dropImage(ctx context.Context, tx *sql.Tx, carID int64) ([]string, error) {
	var name string
	err := tx.QueryRowContext(ctx,
		`DELETE FROM attachments WHERE car_id = ? AND kind = 'car_image' RETURNING file_name`, carID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []string{name}, nil
}

// DeleteImage entfernt das Fahrzeugbild; ohne Bild passiert nichts.
func (s *Store) DeleteImage(ctx context.Context, userID, carID int64) error {
	if err := s.requireOwner(ctx, userID, carID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	old, err := dropImage(ctx, tx, carID)
	if err != nil {
		return err
	}
	if err := rememberImageDecision(ctx, tx, carID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.Files.Remove(old...)
	return nil
}

// rememberImageDecision hält für aus v1 übernommene Fahrzeuge fest, dass der
// Benutzer über das Bild entschieden hat (new_id 0): Ein erneuter Import bringt
// das alte Bild dann nicht zurück.
func rememberImageDecision(ctx context.Context, tx *sql.Tx, carID int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO import_map(source, kind, old_id, new_id)
		SELECT source, 'car_image', old_id, 0 FROM import_map WHERE kind = 'car' AND new_id = ?
		ON CONFLICT DO UPDATE SET new_id = 0`, carID)
	return err
}

// Image liefert Version und Dateipfad des Fahrzeugbilds.
func (s *Store) Image(ctx context.Context, userID, carID int64) (string, string, error) {
	if _, err := s.Access(ctx, userID, carID); err != nil {
		return "", "", err
	}
	var version, name string
	err := s.db.QueryRowContext(ctx,
		`SELECT substr(file_name, 1, 16), file_name FROM attachments WHERE car_id = ? AND kind = 'car_image'`, carID).Scan(&version, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", apperr.ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	path, err := s.Files.Path(name)
	return version, path, err
}
