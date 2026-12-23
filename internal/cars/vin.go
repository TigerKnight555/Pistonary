package cars

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// Gespeichert werden auch kurze Fahrgestellnummern (vor 1981); abgefragt wird
// nur eine 17-stellige FIN ohne I, O und Q.
var (
	storedVIN = regexp.MustCompile(`^[A-Z0-9-]{0,30}$`)
	fullVIN   = regexp.MustCompile(`^[A-HJ-NPR-Z0-9]{17}$`)
)

// NormalizeVIN entfernt Leerzeichen und schreibt groß; ok meldet, ob der Wert
// gespeichert werden darf.
func NormalizeVIN(s string) (string, bool) {
	s = strings.ToUpper(strings.Join(strings.Fields(s), ""))
	return s, storedVIN.MatchString(s)
}

// LookupVIN liefert das Fahrzeug, dessen FIN bei der NHTSA abgefragt werden
// darf: nur für den Besitzer und nur mit vollständiger FIN.
func (s *Store) LookupVIN(ctx context.Context, userID, carID int64) (Car, error) {
	role, err := s.Access(ctx, userID, carID)
	if err != nil {
		return Car{}, err
	}
	if role != RoleOwner {
		return Car{}, apperr.ErrForbidden
	}
	c, err := s.Get(ctx, userID, carID)
	if err != nil {
		return Car{}, err
	}
	if !fullVIN.MatchString(*c.VIN) {
		return Car{}, apperr.Invalid("Für die Abfrage braucht es eine gespeicherte FIN mit genau 17 Zeichen (ohne I, O und Q).")
	}
	return c, nil
}

// SaveVINData speichert die Antwort zur FIN vin. Hat sich die FIN inzwischen
// geändert, wird nichts gespeichert.
func (s *Store) SaveVINData(ctx context.Context, userID, carID int64, vin string, data map[string]string) (Car, error) {
	if err := s.requireOwner(ctx, userID, carID); err != nil {
		return Car{}, err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return Car{}, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE cars SET vin_data = ?, vin_fetched_at = datetime('now')
		WHERE id = ? AND vin = ?`, string(raw), carID, vin)
	if err != nil {
		return Car{}, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return Car{}, err
	} else if n == 0 {
		return Car{}, apperr.Invalid("Die FIN wurde inzwischen geändert. Bitte erneut abfragen.")
	}
	return s.Get(ctx, userID, carID)
}
