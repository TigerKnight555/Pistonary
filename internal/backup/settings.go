package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// Settings sind die Einstellungen der automatischen Sicherung.
type Settings struct {
	Enabled bool   `json:"enabled"`
	Time    string `json:"time"` // HH:MM, Ortszeit
	Keep    int    `json:"keep"` // so viele Sicherungen bleiben
}

// defaultSettings: 02:30, weil der Server um 03:30 neu startet.
func defaultSettings() Settings { return Settings{Enabled: true, Time: "02:30", Keep: 14} }

func (s Settings) clock() (hour, minute int, err error) {
	t, err := time.Parse("15:04", s.Time)
	if err != nil || len(s.Time) != 5 {
		return 0, 0, apperr.Invalid("Die Uhrzeit muss im Format HH:MM angegeben werden.")
	}
	return t.Hour(), t.Minute(), nil
}

func (s Settings) Validate() error {
	if _, _, err := s.clock(); err != nil {
		return err
	}
	if s.Keep < 1 || s.Keep > 365 {
		return apperr.Invalid("Es können 1 bis 365 Sicherungen aufbewahrt werden.")
	}
	return nil
}

// Result ist der Stand der letzten Läufe.
type Result struct {
	LastAttempt *time.Time `json:"lastAttempt"`
	LastSuccess *time.Time `json:"lastSuccess"`
	File        string     `json:"lastFile"`
	Size        int64      `json:"lastSize"`
	Error       string     `json:"lastError"`
	Warning     string     `json:"lastWarning"`
	SecondError string     `json:"secondError"`
	FailDay     string     `json:"failDay"` // Ortsdatum der gezählten Fehlversuche
	Failures    int        `json:"failures"`
}

const (
	keyEnabled = "backup.enabled"
	keyTime    = "backup.time"
	keyKeep    = "backup.keep"
	keyResult  = "backup.result"
)

type store struct{ db *sql.DB }

func (s store) all(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM app_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// load liefert Einstellungen und letzten Stand; ungültige Werte werden durch
// die Standardwerte ersetzt.
func (s store) load(ctx context.Context) (Settings, Result, error) {
	set, res := defaultSettings(), Result{}
	values, err := s.all(ctx)
	// Die Kommandozeile sichert auch Datenbanken von vor Migration 0010.
	if err != nil && !strings.Contains(err.Error(), "no such table: app_settings") {
		return set, res, err
	}
	if v, ok := values[keyEnabled]; ok {
		if b, err := strconv.ParseBool(v); err == nil {
			set.Enabled = b
		}
	}
	if v, ok := values[keyTime]; ok {
		if _, _, err := (Settings{Time: v}).clock(); err == nil {
			set.Time = v
		}
	}
	if v, ok := values[keyKeep]; ok {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 365 {
			set.Keep = n
		}
	}
	if v, ok := values[keyResult]; ok {
		if err := json.Unmarshal([]byte(v), &res); err != nil {
			log.Printf("Sicherung: letzter Stand unlesbar: %v", err)
			res = Result{}
		}
	}
	return set, res, nil
}

const upsert = `INSERT INTO app_settings(key, value) VALUES(?, ?)
	ON CONFLICT(key) DO UPDATE SET value = excluded.value`

func (s store) saveSettings(ctx context.Context, set Settings) error {
	if err := set.Validate(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range map[string]string{
		keyEnabled: strconv.FormatBool(set.Enabled),
		keyTime:    set.Time,
		keyKeep:    strconv.Itoa(set.Keep),
	} {
		if _, err := tx.ExecContext(ctx, upsert, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s store) saveResult(ctx context.Context, res Result) error {
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, upsert, keyResult, string(b))
	return err
}
