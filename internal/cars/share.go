package cars

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// MaxShares ist die größte Zahl an Mitbenutzern je Fahrzeug.
const MaxShares = 20

// Share ist ein Mitbenutzer. Die Liste sieht nur der Besitzer.
type Share struct {
	UserID    int64  `json:"userId"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	CreatedAt string `json:"createdAt"`
}

// Shares liefert die Mitbenutzer, nach Namen sortiert.
func (s *Store) Shares(ctx context.Context, userID, carID int64) ([]Share, error) {
	if err := s.requireOwner(ctx, userID, carID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT u.id, u.name, u.email, s.created_at FROM car_shares s
		JOIN users u ON u.id = s.user_id WHERE s.car_id = ? ORDER BY lower(u.name), u.id`, carID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Share{}
	for rows.Next() {
		var sh Share
		if err := rows.Scan(&sh.UserID, &sh.Name, &sh.Email, &sh.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

// AddShare teilt das Fahrzeug mit dem Konto zu email. admit bremst das
// Durchprobieren von Adressen und läuft nur für den Besitzer.
func (s *Store) AddShare(ctx context.Context, userID, carID int64, email string, admit func() error) (Share, error) {
	var sh Share
	if err := s.requireOwner(ctx, userID, carID); err != nil {
		return sh, err
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return sh, apperr.Invalid("Bitte eine E-Mail-Adresse angeben.")
	}
	if err := admit(); err != nil {
		return sh, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return sh, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT id, name, email FROM users WHERE email = ?`, email).Scan(&sh.UserID, &sh.Name, &sh.Email)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return sh, apperr.Invalid("Zu dieser E-Mail-Adresse gibt es kein Konto. Die Person muss sich zuerst registrieren.")
	case err != nil:
		return sh, err
	case sh.UserID == userID:
		return sh, apperr.Invalid("Mit dir selbst kannst du nicht teilen.")
	}
	var count int
	var already bool
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), ifnull(max(user_id = ?), 0) FROM car_shares WHERE car_id = ?`,
		sh.UserID, carID).Scan(&count, &already); err != nil {
		return sh, err
	}
	switch {
	case already:
		return sh, apperr.Invalid("Mit diesem Konto ist das Fahrzeug schon geteilt.")
	case count >= MaxShares:
		return sh, apperr.Invalid("Ein Fahrzeug lässt sich mit höchstens 20 Personen teilen.")
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO car_shares(car_id, user_id) VALUES(?, ?) RETURNING created_at`,
		carID, sh.UserID).Scan(&sh.CreatedAt); err != nil {
		return sh, err
	}
	return sh, tx.Commit()
}

// RemoveShare beendet eine Freigabe: der Besitzer jede, ein Mitbenutzer nur die
// eigene. Sie wirkt ab der nächsten Anfrage.
func (s *Store) RemoveShare(ctx context.Context, userID, carID, member int64) error {
	role, err := s.Access(ctx, userID, carID)
	if err != nil {
		return err
	}
	if role != RoleOwner && member != userID {
		return apperr.ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM car_shares WHERE car_id = ? AND user_id = ?`, carID, member)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(apperr.ErrNotFound, err)
	}
	if err := AdoptTypes(ctx, tx, carID); err != nil {
		return err
	}
	return tx.Commit()
}
