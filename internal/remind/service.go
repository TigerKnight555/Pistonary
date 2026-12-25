// Package remind schickt Fälligkeiten als Discord-Nachricht an den Webhook des
// Benutzers oder als E-Mail: einmal bei "bald fällig" und einmal bei "überfällig" je Eintrag und
// Fälligkeitszyklus, höchstens ein Lauf je Tag zur gewählten Uhrzeit.
package remind

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/backup"
	"github.com/TigerKnight555/Pistonary/internal/due"
)

const (
	maxAttempts = 3 // Fehlversuche je Lauf, danach erst am nächsten Tag
	retryDelay  = time.Hour
	poll        = time.Minute
)

type config struct {
	UserID              int64
	Channel, Webhook    string // Webhook nur bei viaDiscord
	Maint, Todos, Tires bool
	Time                string
	Error, Warning      string
	Primed, Rebaseline  bool
	LastRunDay, RetryAt string
	Attempts            int
	LastSentAt          string

	// Meldungen zur Sicherung (alert.go)
	Admin, Backup                               bool
	BackupAlert, BackupAlertDay, BackupCheckDay string

	ResetCode bool // Einmal-Codes für ein vergessenes Passwort (reset.go)
}

const columns = `user_id, webhook_url, notify_maint, notify_todos, notify_tires, send_time, error, warning,
	primed, rebaseline, last_run_day, retry_at, attempts, last_sent_at,
	COALESCE((SELECT is_admin FROM users WHERE users.id = user_id), 0), notify_backup, backup_alert, backup_alert_day, backup_check_day, reset_code, channel`

func scan(r interface{ Scan(...any) error }) (config, error) {
	var c config
	err := r.Scan(&c.UserID, &c.Webhook, &c.Maint, &c.Todos, &c.Tires, &c.Time, &c.Error, &c.Warning,
		&c.Primed, &c.Rebaseline, &c.LastRunDay, &c.RetryAt, &c.Attempts, &c.LastSentAt,
		&c.Admin, &c.Backup, &c.BackupAlert, &c.BackupAlertDay, &c.BackupCheckDay, &c.ResetCode, &c.Channel)
	return c, err
}

// Options sind nur für Tests gedacht; die Nullwerte gelten im Betrieb.
type Options struct {
	Base     string // ersetzt die Adresse von Discord
	Now      func() time.Time
	Location *time.Location
}

type Service struct {
	db       *sql.DB
	source   *due.Source
	sender   sender
	now      func() time.Time
	location *time.Location
	tests    limiter
	alerts   alertGuard

	// Backup liefert den Stand der Sicherung; nil = keine Meldungen dazu.
	Backup func(context.Context) (backup.Health, error)
	// Mail ist der Weg per E-Mail; nil = nur Discord. Vor Run setzen.
	Mail Mailer
	// Confirm prüft das Passwort, bevor Codes an einen Kanal gehen; bei false ist
	// die Antwort geschrieben. nil = Codes lassen sich nicht einschalten.
	Confirm func(w http.ResponseWriter, r *http.Request, userID int64, password string) bool
}

func New(db *sql.DB, o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Location == nil {
		o.Location = time.Local
	}
	return &Service{db: db, source: due.New(db), sender: sender{base: o.Base, sleep: wait},
		now: o.Now, location: o.Location, alerts: alertGuard{}}
}

// Run prüft jede Minute, ob jemand an der Reihe ist, bis ctx endet. Die
// Zeitschaltung fängt Zeitumstellungen und Uhrsprünge ab.
func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		s.Tick(ctx)
		if wait(ctx, poll) != nil {
			return
		}
	}
}

// Tick führt alle fälligen Läufe einmal aus. Wer sein vorläufiges Passwort noch
// ändern muss, bekommt nichts.
func (s *Service) Tick(ctx context.Context) {
	configs, err := s.active(ctx)
	if err != nil {
		log.Printf("Erinnerungen: lesen: %v", err)
		return
	}
	for _, c := range configs {
		if ctx.Err() != nil {
			return
		}
		if err := s.process(ctx, c); err != nil {
			log.Printf("Erinnerungen für Benutzer %d: %v", c.UserID, err)
		}
		if err := s.alert(ctx, c); err != nil {
			log.Printf("Meldung zur Sicherung für Benutzer %d: %v", c.UserID, err)
		}
	}
}

// active liest alle Zeilen vollständig: während HTTP läuft, hält niemand die
// Datenbank.
func (s *Service) active(ctx context.Context) ([]config, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+columns+` FROM discord_reminders WHERE error = ''
		AND user_id IN (SELECT id FROM users WHERE must_change_password = 0) ORDER BY user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []config
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// isDue: heute noch nicht gelaufen und die Uhrzeit erreicht, oder ein ganzer Tag
// wurde verpasst (Server war aus).
func isDue(c config, now time.Time) bool {
	today := now.Format(time.DateOnly)
	if c.LastRunDay == today {
		return false
	}
	if c.RetryAt != "" {
		if at, err := time.Parse(time.RFC3339, c.RetryAt); err == nil && now.Before(at) && at.Sub(now) <= 2*maxBackoff {
			return false
		}
	}
	at, err := time.Parse("15:04", c.Time)
	if err != nil {
		return false
	}
	y, m, d := now.Date()
	// time.Date: je Kalendertag genau ein Zeitpunkt, auch bei der Zeitumstellung.
	if !now.Before(time.Date(y, m, d, at.Hour(), at.Minute(), 0, 0, now.Location())) {
		return true
	}
	return c.LastRunDay != "" && c.LastRunDay < time.Date(y, m, d-1, 12, 0, 0, 0, now.Location()).Format(time.DateOnly)
}

// prune vergisst Gemeldetes, das nicht mehr ansteht: wird es wieder fällig, kommt
// erneut eine Nachricht.
func (s *Service) prune(ctx context.Context, c config, entries []due.Entry) error {
	open := map[[2]string]bool{}
	for _, e := range entries {
		if e.Stage != due.StageNone {
			open[[2]string{e.Key, e.Cycle}] = true
		}
	}
	sent, err := s.sent(ctx, c.UserID)
	if err != nil {
		return err
	}
	for k := range sent {
		if open[k] {
			continue
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM discord_sent WHERE user_id = ? AND item_key = ? AND cycle = ?`,
			c.UserID, k[0], k[1]); err != nil {
			return err
		}
	}
	return nil
}

// sent liefert die schon gemeldete Stufe je Eintrag und Zyklus.
func (s *Service) sent(ctx context.Context, userID int64) (map[[2]string]int, error) {
	sent := map[[2]string]int{}
	rows, err := s.db.QueryContext(ctx, `SELECT item_key, cycle, stage FROM discord_sent WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, cycle string
		var stage int
		if err := rows.Scan(&key, &cycle, &stage); err != nil {
			return nil, err
		}
		sent[[2]string{key, cycle}] = stage
	}
	return sent, rows.Err()
}

// pending sind die gewünschten Einträge, die noch nicht gemeldet wurden.
func (s *Service) pending(ctx context.Context, c config, today string) ([]due.Entry, error) {
	entries, err := s.source.Collect(ctx, c.UserID, today)
	if err != nil {
		return nil, err
	}
	return s.unsent(ctx, c, entries)
}

func (s *Service) unsent(ctx context.Context, c config, entries []due.Entry) ([]due.Entry, error) {
	sent, err := s.sent(ctx, c.UserID)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{due.CategoryMaint: c.Maint, due.CategoryTodo: c.Todos, due.CategoryTire: c.Tires}
	var out []due.Entry
	for _, e := range entries {
		if wanted[e.Category] && e.Stage > sent[[2]string{e.Key, e.Cycle}] {
			out = append(out, e)
		}
	}
	return out, nil
}

// mark merkt sich die Einträge, sofern noch derselbe Weg eingetragen ist.
func (s *Service) mark(ctx context.Context, c config, entries []due.Entry) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, e := range entries {
		if _, err := tx.ExecContext(ctx, `INSERT INTO discord_sent(user_id, item_key, cycle, stage)
			SELECT user_id, ?, ?, ? FROM discord_reminders WHERE user_id = ? AND webhook_url = ? AND channel = ?
			ON CONFLICT(user_id, item_key, cycle) DO UPDATE SET stage = max(stage, excluded.stage)`,
			e.Key, e.Cycle, e.Stage, c.UserID, c.Webhook, c.Channel); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) update(ctx context.Context, c config, set string, args ...any) error {
	_, err := s.db.ExecContext(ctx, `UPDATE discord_reminders SET `+set+` WHERE user_id = ? AND webhook_url = ? AND channel = ?`,
		append(args, c.UserID, c.Webhook, c.Channel)...)
	return err
}

func (s *Service) process(ctx context.Context, c config) error {
	now := s.now().In(s.location)
	today := now.Format(time.DateOnly)
	if c.Rebaseline {
		// Nach einer Wiederherstellung: was ansteht, gilt als bekannt.
		if c.Primed {
			entries, err := s.pending(ctx, c, today)
			if err != nil {
				return err
			}
			if err := s.mark(ctx, c, entries); err != nil {
				return err
			}
		}
		// Der Meldestand zur Sicherung stammt aus der alten Datenbank.
		return s.update(ctx, c, `rebaseline = 0, backup_alert = '', backup_alert_day = '', backup_check_day = ''`)
	}
	if !isDue(c, now) {
		return nil
	}
	all, err := s.source.Collect(ctx, c.UserID, today)
	if err != nil {
		return err
	}
	if err := s.prune(ctx, c, all); err != nil {
		return err
	}
	entries, err := s.unsent(ctx, c, all)
	if err != nil {
		return err
	}
	messages := build(entries, !c.Primed)
	// Erst vermerken, dann senden: lässt sich nichts schreiben, geht nichts
	// hinaus, sonst käme dieselbe Nachricht jede Minute erneut.
	if len(messages) > 0 {
		if err := s.update(ctx, c, `last_run_day = ?`, today); err != nil {
			return err
		}
	}
	for _, m := range messages {
		if err := s.deliver(ctx, c, m.text); err != nil {
			if ctx.Err() != nil {
				// Der Server beendet sich: nach dem Start noch einmal.
				return s.update(context.WithoutCancel(ctx), c, `last_run_day = ?`, c.LastRunDay)
			}
			return s.failed(ctx, c, now, err)
		}
		if err := s.mark(ctx, c, m.items); err != nil {
			return err
		}
	}
	sentAt := c.LastSentAt
	if len(messages) > 0 {
		sentAt = now.UTC().Format(time.RFC3339)
	}
	return s.update(ctx, c, `primed = 1, last_run_day = ?, retry_at = '', attempts = 0, warning = '', last_sent_at = ?`,
		today, sentAt)
}

func (s *Service) failed(ctx context.Context, c config, now time.Time, cause error) error {
	if errors.Is(cause, errGone) {
		return s.update(ctx, c, `error = ?, warning = '', retry_at = '', attempts = 0`, cause.Error())
	}
	attempts := c.Attempts + 1
	if errors.Is(cause, errRejected) || attempts >= maxAttempts {
		return s.update(ctx, c, `last_run_day = ?, retry_at = '', attempts = 0, warning = ?`,
			now.Format(time.DateOnly), cause.Error())
	}
	delay := retryDelay
	var rl rateLimited
	if errors.As(cause, &rl) {
		delay = max(rl.after, poll)
	}
	return s.update(ctx, c, `last_run_day = ?, retry_at = ?, attempts = ?, warning = ?`,
		c.LastRunDay, now.Add(delay).UTC().Format(time.RFC3339), attempts, cause.Error())
}

func (s *Service) load(ctx context.Context, userID int64) (config, bool, error) {
	c, err := scan(s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM discord_reminders WHERE user_id = ?`, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return config{UserID: userID, Channel: viaDiscord, Maint: true, Todos: true, Tires: true, Backup: true, Time: "08:00"}, false, nil
	}
	return c, err == nil, err
}

var errNotConfigured = apperr.Invalid("Bitte zuerst die Erinnerungen einrichten.")
