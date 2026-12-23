package cars

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// Belege und Fotos eines Termins sowie Fotos vom Typenschild. Das Fahrzeugbild
// (kind car_image) läuft über eigene Wege (image.go).
const (
	KindInvoice = "invoice"
	KindPhoto   = "photo"
	KindPlate   = "plate"

	MaxVisitAttachments = 10
	MaxPlates           = 5
)

// Attachment: Version wechselt mit der Datei und gehört in die Adresse.
type Attachment struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Version string `json:"version"`
}

var (
	errVisitFull  = apperr.Invalid(fmt.Sprintf("Je Termin sind höchstens %d Bilder möglich.", MaxVisitAttachments))
	errPlatesFull = apperr.Invalid(fmt.Sprintf("Je Fahrzeug sind höchstens %d Typenschild-Fotos möglich.", MaxPlates))
)

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

// CheckKey prüft den Wiederholungsschlüssel eines Clients; leer = keiner.
func CheckKey(key string) error {
	if key != "" && !keyPattern.MatchString(key) {
		return apperr.Invalid("Ungültiger Wiederholungsschlüssel.")
	}
	return nil
}

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// slot beschreibt, wohin ein neues Bild gehört: an einen Termin oder (visitID
// nil) als Typenschild-Foto an das Fahrzeug.
type slot struct {
	userID  int64
	carID   int64
	visitID *int64
	kind    string
	key     string // Wiederholungsschlüssel, leer = keiner
}

// existing liefert das Bild, das mit diesem Schlüssel schon an diesem Ziel liegt.
func (sl slot) existing(ctx context.Context, q querier) (Attachment, bool, error) {
	var a Attachment
	if sl.key == "" {
		return a, false, nil
	}
	err := q.QueryRowContext(ctx, `SELECT id, kind, substr(file_name, 1, 16) FROM attachments
		WHERE car_id = ? AND ifnull(visit_id, 0) = ifnull(?, 0) AND idem_key = ?`,
		sl.carID, sl.visitID, sl.key).Scan(&a.ID, &a.Kind, &a.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return a, false, nil
	}
	return a, err == nil, err
}

func (sl slot) check(ctx context.Context, q querier) error {
	// Ziel und Anzahl in einer Abfrage: Termin bzw. Fahrzeug kann inzwischen weg sein.
	query, args, limit, full := `SELECT (SELECT COUNT(*) FROM attachments WHERE car_id = cars.id AND kind = 'plate')
		FROM cars WHERE id = ?`, []any{sl.carID}, MaxPlates, errPlatesFull
	if sl.visitID != nil {
		query, args, limit, full = `SELECT (SELECT COUNT(*) FROM attachments WHERE visit_id = visits.id)
			FROM visits WHERE id = ? AND car_id = ?`, []any{*sl.visitID, sl.carID}, MaxVisitAttachments, errVisitFull
	}
	var n int
	err := q.QueryRowContext(ctx, query, args...).Scan(&n)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return apperr.ErrNotFound
	case err != nil:
		return err
	case n >= limit:
		return full
	}
	return nil
}

// visitSlot prüft den Zugriff auf den Termin.
func (s *Store) visitSlot(ctx context.Context, userID, visitID int64, kind string) (slot, error) {
	var carID int64
	err := s.db.QueryRowContext(ctx, `SELECT car_id FROM visits WHERE id = ?`, visitID).Scan(&carID)
	if errors.Is(err, sql.ErrNoRows) {
		return slot{}, apperr.ErrNotFound
	}
	if err != nil {
		return slot{}, err
	}
	if _, err := s.Access(ctx, userID, carID); err != nil {
		return slot{}, err
	}
	if kind == "" {
		kind = KindPhoto
	}
	if kind != KindPhoto && kind != KindInvoice {
		return slot{}, apperr.Invalid("Unbekannte Bildart.")
	}
	return slot{userID: userID, carID: carID, visitID: &visitID, kind: kind}, nil
}

// addAttachment speichert das verarbeitete JPEG: erst die Datei, dann der
// Datensatz, wie beim Fahrzeugbild.
func (s *Store) addAttachment(ctx context.Context, sl slot, jpeg []byte) (Attachment, error) {
	name, err := s.Files.Write(jpeg)
	if err != nil {
		return Attachment{}, err
	}
	a, replay, err := s.insertAttachment(ctx, sl, name, len(jpeg))
	if err != nil || replay {
		s.Files.Remove(name)
	}
	return a, err
}

// insertAttachment: replay = das Bild gab es schon, nichts wurde eingetragen.
func (s *Store) insertAttachment(ctx context.Context, sl slot, name string, size int) (a Attachment, replay bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Attachment{}, false, err
	}
	defer tx.Rollback()
	// Die Freigabe kann während der Bildverarbeitung geendet haben.
	if _, err = access(ctx, tx, sl.userID, sl.carID); err != nil {
		return Attachment{}, false, err
	}
	// Vor der Anzahl: die Wiederholung zählt nicht gegen das Limit.
	if a, replay, err = sl.existing(ctx, tx); err != nil || replay {
		return a, replay, err
	}
	if err := sl.check(ctx, tx); err != nil {
		return Attachment{}, false, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO attachments(car_id, visit_id, kind, file_name, content_type, size_bytes, idem_key)
		VALUES(?, ?, ?, ?, 'image/jpeg', ?, NULLIF(?, ''))`, sl.carID, sl.visitID, sl.kind, name, size, sl.key)
	if err != nil {
		return Attachment{}, false, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Attachment{}, false, err
	}
	return Attachment{ID: id, Kind: sl.kind, Version: name[:16]}, false, tx.Commit()
}

// Plates liefert die Typenschild-Fotos.
func (s *Store) Plates(ctx context.Context, userID, carID int64) ([]Attachment, error) {
	if _, err := s.Access(ctx, userID, carID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, kind, substr(file_name, 1, 16) FROM attachments
		WHERE car_id = ? AND kind = 'plate' ORDER BY id`, carID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.Kind, &a.Version); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// attachment prüft den Zugriff und liefert Rolle, Art und Dateiname.
func (s *Store) attachment(ctx context.Context, userID, id int64) (role Role, carID int64, kind, name string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT car_id, kind, file_name FROM attachments WHERE id = ? AND kind <> 'car_image'`,
		id).Scan(&carID, &kind, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return RoleNone, 0, "", "", apperr.ErrNotFound
	}
	if err != nil {
		return RoleNone, 0, "", "", err
	}
	role, err = s.Access(ctx, userID, carID)
	return role, carID, kind, name, err
}

func (s *Store) DeleteAttachment(ctx context.Context, userID, id int64) error {
	role, carID, kind, name, err := s.attachment(ctx, userID, id)
	if err != nil {
		return err
	}
	// Typenschild-Fotos gehören zu den FIN-Daten.
	if kind == KindPlate && role != RoleOwner {
		return apperr.ErrForbidden
	}
	if err := s.Write(ctx, userID, carID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, id)
		return err
	}); err != nil {
		return err
	}
	s.Files.Remove(name)
	return nil
}

// DropVisitAttachments löscht die Datensätze eines Termins und nennt die
// Dateien; der Aufrufer entfernt sie nach dem Commit.
func DropVisitAttachments(ctx context.Context, tx *sql.Tx, visitID int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `DELETE FROM attachments WHERE visit_id = ? RETURNING file_name`, visitID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}
