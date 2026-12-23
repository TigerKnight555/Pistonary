// Package prefs sind die Einstellungen eines Benutzers (users.settings): ein
// geprüftes Struct mit Standardwerten. Unbekannte Schlüssel bleiben beim
// Schreiben erhalten, damit eine ältere oder neuere Version nichts löscht.
package prefs

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

const (
	DefaultSoonDays = 30
	DefaultSoonKm   = 1000
	maxSoonDays     = 365
	maxSoonKm       = 20000
	maxList         = 20       // Einträge einer Liste in einer Änderung
	maxStored       = 16 << 10 // Bytes aller gespeicherten Einstellungen
)

// Ansichten und Typen der Diagramme (ChartViews gilt auch für internal/fuel).
var (
	ChartViews = []string{"cons", "cost", "ppl", "mileage", "price", "amount"}
	ChartTypes = []string{"line", "bar"}
)

// Colors sind eigene Farben als #rrggbb.
type Colors struct {
	Primary   string `json:"primary"`
	Secondary string `json:"secondary"`
	Accent    string `json:"accent"`
}

type Settings struct {
	Theme         string   `json:"theme"`     // system, light, dark
	Colors        *Colors  `json:"colors"`    // nil = Standardfarben
	AutoColor     bool     `json:"autoColor"` // Farben aus dem Foto des gewählten Fahrzeugs
	Unit          string   `json:"unit"`      // km oder mi, Vorgabe für neue Fahrzeuge
	ChartViews    []string `json:"chartViews"`
	ChartTypes    []string `json:"chartTypes"`
	SoonDays      int      `json:"soonDays"`
	SoonKm        int      `json:"soonKm"`
	SelectedCarID *int64   `json:"selectedCarId"`
}

func Default() Settings {
	return Settings{
		Theme: "system", Unit: "km", SoonDays: DefaultSoonDays, SoonKm: DefaultSoonKm,
		ChartViews: slices.Clone(ChartViews), ChartTypes: slices.Clone(ChartTypes),
	}
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// field prüft einen Wert und übernimmt ihn in s.
func field(s *Settings, key string, raw json.RawMessage) error {
	isNull := string(bytes.TrimSpace(raw)) == "null"
	decode := func(v any) error {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		if isNull || d.Decode(v) != nil {
			return apperr.Invalid(fmt.Sprintf("Ungültiger Wert für %q.", key))
		}
		return nil
	}
	switch key {
	case "theme":
		var v string
		if err := decode(&v); err != nil {
			return err
		}
		if v != "system" && v != "light" && v != "dark" {
			return apperr.Invalid("Das Design muss System, Hell oder Dunkel sein.")
		}
		s.Theme = v
	case "colors":
		if isNull {
			s.Colors = nil
			return nil
		}
		var c Colors
		if err := decode(&c); err != nil {
			return err
		}
		for _, v := range []string{c.Primary, c.Secondary, c.Accent} {
			if !hexColor.MatchString(v) {
				return apperr.Invalid("Farben müssen im Format #rrggbb angegeben werden.")
			}
		}
		s.Colors = &c
	case "autoColor":
		var v bool
		if err := decode(&v); err != nil {
			return err
		}
		s.AutoColor = v
	case "unit":
		var v string
		if err := decode(&v); err != nil {
			return err
		}
		if v != "km" && v != "mi" {
			return apperr.Invalid("Die Einheit muss km oder mi sein.")
		}
		s.Unit = v
	case "chartViews", "chartTypes":
		var v []string
		if err := decode(&v); err != nil {
			return err
		}
		if len(v) > maxList {
			return apperr.Invalid(fmt.Sprintf("Ungültiger Wert für %q.", key))
		}
		all := ChartViews
		if key == "chartTypes" {
			all = ChartTypes
		}
		// In fester Reihenfolge und ohne Doppelte.
		var out []string
		for _, a := range all {
			if slices.Contains(v, a) {
				out = append(out, a)
			}
		}
		if len(out) == 0 || slices.ContainsFunc(v, func(x string) bool { return !slices.Contains(all, x) }) {
			return apperr.Invalid("Mindestens eine bekannte Ansicht und ein Diagrammtyp müssen aktiv bleiben.")
		}
		if key == "chartViews" {
			s.ChartViews = out
		} else {
			s.ChartTypes = out
		}
	case "soonDays", "soonKm":
		var v int
		if err := decode(&v); err != nil {
			return err
		}
		if key == "soonDays" {
			if v < 0 || v > maxSoonDays {
				return apperr.Invalid("Die Vorwarnzeit muss zwischen 0 und 365 Tagen liegen.")
			}
			s.SoonDays = v
		} else {
			if v < 0 || v > maxSoonKm {
				return apperr.Invalid("Die Vorwarnstrecke muss zwischen 0 und 20000 km liegen.")
			}
			s.SoonKm = v
		}
	case "selectedCarId":
		if isNull {
			s.SelectedCarID = nil
			return nil
		}
		var v int64
		if err := decode(&v); err != nil {
			return err
		}
		if v <= 0 {
			return apperr.Invalid("Unbekanntes Fahrzeug.")
		}
		s.SelectedCarID = &v
	default:
		return apperr.Invalid(fmt.Sprintf("Unbekannte Einstellung %q.", key))
	}
	return nil
}

func object(stored string) map[string]json.RawMessage {
	m := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(stored), &m) != nil || m == nil {
		return map[string]json.RawMessage{}
	}
	return m
}

// Parse liest den gespeicherten Stand; fehlende oder ungültige Werte werden
// durch die Standardwerte ersetzt.
func Parse(stored string) Settings {
	s := Default()
	for k, v := range object(stored) {
		_ = field(&s, k, v) // ungültig: der Standardwert bleibt
	}
	return s
}

// Merge übernimmt die Werte aus patch in den gespeicherten Stand, und zwar in
// der geprüften Form. Nicht genannte und unbekannte gespeicherte Schlüssel
// bleiben unverändert.
func Merge(stored string, patch map[string]json.RawMessage) (string, error) {
	m := object(stored)
	var checked Settings
	for k, v := range patch {
		if err := field(&checked, k, v); err != nil {
			return "", err
		}
	}
	b, err := json.Marshal(checked)
	if err != nil {
		return "", err
	}
	normalised := object(string(b))
	for k := range patch {
		m[k] = normalised[k]
	}
	if b, err = json.Marshal(m); err != nil {
		return "", err
	}
	if len(b) > maxStored {
		return "", apperr.Invalid("Die Einstellungen sind zu groß.")
	}
	return string(b), nil
}

// Queryer sind *sql.DB und *sql.Tx.
type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Load liefert die Einstellungen des Benutzers.
func Load(ctx context.Context, q Queryer, userID int64) (Settings, error) {
	var stored string
	err := q.QueryRowContext(ctx, `SELECT settings FROM users WHERE id = ?`, userID).Scan(&stored)
	if err != nil {
		return Settings{}, err
	}
	return Parse(stored), nil
}

// Save führt patch mit dem Stand in der Datenbank zusammen. q muss eine
// Transaktion sein, damit gleichzeitige Änderungen sich nicht überschreiben.
func Save(ctx context.Context, q Queryer, userID int64, patch map[string]json.RawMessage) (Settings, error) {
	var stored string
	if err := q.QueryRowContext(ctx, `SELECT settings FROM users WHERE id = ?`, userID).Scan(&stored); err != nil {
		return Settings{}, err
	}
	merged, err := Merge(stored, patch)
	if err != nil {
		return Settings{}, err
	}
	if _, err := q.ExecContext(ctx, `UPDATE users SET settings = ? WHERE id = ?`, merged, userID); err != nil {
		return Settings{}, err
	}
	return Parse(merged), nil
}
