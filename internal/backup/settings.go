package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"maps"
	"slices"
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
	FailDay     string     `json:"failDay"` // Ortsdatum der gezählten Fehlversuche
	Failures    int        `json:"failures"`

	// Own sind die Sicherungen, die diese Installation im Hauptziel angelegt hat.
	// Nur sie löscht die Aufbewahrung.
	Own []string `json:"own,omitempty"`
	// Counts ist der Vergleichswert für auffällig geschrumpfte Daten, HoldUntil das
	// Ende der Schonfrist, in der dann keine alte Sicherung gelöscht wird.
	Counts    *Counts    `json:"counts,omitempty"`
	HoldUntil *time.Time `json:"holdUntil,omitempty"`
}

// fail zählt einen Fehlversuch am Ortstag von now.
func (r *Result) fail(now time.Time, msg string) {
	at, day := now.UTC(), now.Format(time.DateOnly)
	if r.FailDay != day {
		r.FailDay, r.Failures = day, 0
	}
	r.LastAttempt, r.Error = &at, msg
	r.Failures++
}

const holdFor = 30 * 24 * time.Hour

// plausible vergleicht mit der vorigen Sicherung. Sind auf einmal weniger als
// halb so viele Benutzer oder Fahrzeuge da, bleiben alte Sicherungen 30 Tage
// lang liegen; danach gilt der neue Umfang als gewollt.
func (r *Result) plausible(c Counts, now time.Time) bool {
	if r.Counts != nil && (c.Users*2 < r.Counts.Users || c.Cars*2 < r.Counts.Cars) {
		end := now.Add(holdFor).UTC()
		if r.HoldUntil == nil || r.HoldUntil.After(end) {
			r.HoldUntil = &end
		}
		if now.Before(*r.HoldUntil) {
			return false
		}
	}
	r.Counts, r.HoldUntil = &c, nil
	return true
}

// secondState ist der Stand des zweiten Ziels. Er steht getrennt von Result,
// weil die Kopie läuft, während schon die nächste Sicherung beginnen darf.
type secondState struct {
	Error string   `json:"error"`
	Own   []string `json:"own,omitempty"` // dorthin kopierte Dateien
}

const (
	keyEnabled = "backup.enabled"
	keyTime    = "backup.time"
	keyKeep    = "backup.keep"
	keyResult  = "backup.result"
	keySecond  = "backup.second"
	keyPrefix  = "backup."
)

const noSettings = "no such table: app_settings"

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
	if err != nil && !strings.Contains(err.Error(), noSettings) {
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
	if v, ok := values[keyResult]; ok && v != "" {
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
	return s.put(ctx, map[string]string{
		keyEnabled: strconv.FormatBool(set.Enabled),
		keyTime:    set.Time,
		keyKeep:    strconv.Itoa(set.Keep),
	})
}

// put schreibt alle Werte oder keinen.
func (s store) put(ctx context.Context, values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range values {
		if _, err := tx.ExecContext(ctx, upsert, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s store) saveJSON(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, upsert, key, string(b))
	return err
}

// without liefert die Namen aus names, die nicht in drop stehen.
func without(names, drop []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return slices.Contains(drop, n) })
}

// saveOwn speichert einen Stand mit Own-Liste. Was inzwischen ein anderer
// Prozess eingetragen hat, bleibt; nur gone entfällt. value bekommt die
// vereinigte Liste.
func (s store) saveOwn(ctx context.Context, key string, own, gone []string, value func([]string) any) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Zuerst schreiben: So hält die Transaktion die Schreibsperre schon beim Lesen.
	if _, err := tx.ExecContext(ctx, `INSERT INTO app_settings(key, value) VALUES(?, '') ON CONFLICT(key) DO NOTHING`, key); err != nil {
		return err
	}
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, key).Scan(&raw); err != nil {
		return err
	}
	var stored struct {
		Own []string `json:"own"`
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &stored); err != nil {
			log.Printf("Sicherung: gespeicherter Stand unlesbar: %v", err)
		}
	}
	merged := append(stored.Own, without(own, stored.Own)...)
	b, err := json.Marshal(value(without(merged, gone)))
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, upsert, key, string(b)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s store) saveResult(ctx context.Context, res Result, gone ...string) error {
	return s.saveOwn(ctx, keyResult, res.Own, gone, func(own []string) any {
		res.Own = own
		return res
	})
}

func (s store) saveSecond(ctx context.Context, st secondState, gone []string) error {
	return s.saveOwn(ctx, keySecond, st.Own, gone, func(own []string) any {
		st.Own = own
		return st
	})
}

func (s store) loadSecond(ctx context.Context) (st secondState, err error) {
	values, err := s.all(ctx)
	if err != nil {
		if strings.Contains(err.Error(), noSettings) {
			err = nil
		}
		return st, err
	}
	if v := values[keySecond]; v != "" {
		if err := json.Unmarshal([]byte(v), &st); err != nil {
			log.Printf("Sicherung: Stand des zweiten Ziels unlesbar: %v", err)
			st = secondState{}
		}
	}
	return st, nil
}

// own liefert alle backup.*-Werte und den Registrierungsschalter. Sie gehören
// zur Installation und überstehen eine Wiederherstellung.
func (s store) own(ctx context.Context) (map[string]string, error) {
	values, err := s.all(ctx)
	maps.DeleteFunc(values, func(k, _ string) bool {
		return !strings.HasPrefix(k, keyPrefix) && !strings.HasPrefix(k, "registration.")
	})
	return values, err
}

// hasUsers: Vor der ersten Registrierung gibt es nichts zu sichern.
func (s store) hasUsers(ctx context.Context) (ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users)`).Scan(&ok)
	return ok, err
}
