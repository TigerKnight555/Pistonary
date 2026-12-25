package remind

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

const (
	testMax    = 3
	testWindow = 5 * time.Minute
)

// limiter bremst die Testnachrichten je Benutzer.
type limiter struct {
	mu   sync.Mutex
	hits map[int64][]time.Time
}

func (l *limiter) take(id int64, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = map[int64][]time.Time{}
	}
	var recent []time.Time
	for _, t := range l.hits[id] {
		if now.Sub(t) < testWindow {
			recent = append(recent, t)
		}
	}
	if len(recent) >= testMax {
		l.hits[id] = recent
		return false
	}
	l.hits[id] = append(recent, now)
	return true
}

// view ist alles, was die Oberfläche erfährt: nie die Adresse selbst.
type view struct {
	Configured bool   `json:"configured"`
	Channel    string `json:"channel"`
	MailReady  bool   `json:"mailReady"` // E-Mail ist wählbar
	Hint       string `json:"hint"`      // letzte Zeichen der Adresse
	Maint      bool   `json:"maint"`
	Todos      bool   `json:"todos"`
	Tires      bool   `json:"tires"`
	Backup     bool   `json:"backup"` // wirkt nur bei Administratoren
	ResetCode  bool   `json:"resetCode"`
	Time       string `json:"time"`
	Error      string `json:"error"`
	Warning    string `json:"warning"`
	LastSentAt string `json:"lastSentAt"`
	Timezone   string `json:"timezone"`
}

func (s *Service) view(ctx context.Context, c config, found bool) view {
	name, _ := s.now().In(s.location).Zone()
	if n := s.location.String(); n != "Local" {
		name = n
	}
	v := view{Configured: found, Channel: c.Channel, MailReady: s.Mail != nil && s.Mail.Ready(ctx), Maint: c.Maint, Todos: c.Todos, Tires: c.Tires, Backup: c.Backup, ResetCode: c.ResetCode, Time: c.Time,
		Error: c.Error, Warning: c.Warning, LastSentAt: c.LastSentAt, Timezone: name}
	if len(c.Webhook) > 4 {
		v.Hint = c.Webhook[len(c.Webhook)-4:]
	}
	return v
}

var clock = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Routes registriert /api/reminders.
func (s *Service) Routes(mux httpx.Router, require func(http.Handler) http.Handler) {
	handle := func(pattern string, f func(http.ResponseWriter, *http.Request, int64) error) {
		mux.Handle(pattern, require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, _ := auth.UserFrom(r.Context())
			w.Header().Set("Cache-Control", "no-store")
			if err := f(w, r, u.ID); err != nil {
				httpx.WriteAppError(w, err)
			}
		})))
	}
	handle("GET /api/reminders", s.get)
	handle("PUT /api/reminders", s.put)
	handle("DELETE /api/reminders", s.delete)
	handle("GET /api/reminders/preview", s.preview)
	handle("POST /api/reminders/test", s.test)
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, userID int64) error {
	c, found, err := s.load(r.Context(), userID)
	if err == nil {
		httpx.WriteJSON(w, http.StatusOK, s.view(r.Context(), c, found))
	}
	return err
}

func (s *Service) put(w http.ResponseWriter, r *http.Request, userID int64) error {
	var in struct {
		Channel    string `json:"channel"`    // leer = behalten
		WebhookURL string `json:"webhookUrl"` // leer = behalten
		Maint      bool   `json:"maint"`
		Todos      bool   `json:"todos"`
		Tires      bool   `json:"tires"`
		Backup     *bool  `json:"backup"`    // fehlt = behalten
		ResetCode  *bool  `json:"resetCode"` // fehlt = behalten
		Password   string `json:"password"`  // nötig, wenn Codes neu an einen Kanal gehen
		Time       string `json:"time"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		// Die Meldung des Dekoders könnte Teile der Eingabe wiederholen.
		return apperr.Invalid("Ungültige Anfrage.")
	}
	if !clock.MatchString(in.Time) {
		return apperr.Invalid("Bitte eine Uhrzeit im Format HH:MM angeben.")
	}
	old, found, err := s.load(r.Context(), userID)
	if err != nil {
		return err
	}
	channel := in.Channel
	if channel == "" {
		channel = old.Channel
	}
	if channel != viaDiscord && channel != viaEmail {
		return apperr.Invalid("Unbekannter Weg für Erinnerungen.")
	}
	webhook := old.Webhook
	if channel == viaEmail {
		if s.Mail == nil || !s.Mail.Ready(r.Context()) {
			return apperr.Invalid("Der E-Mail-Versand ist nicht eingerichtet. Das macht ein Admin unter „System“.")
		}
		in.WebhookURL, webhook = "", ""
	} else if strings.TrimSpace(in.WebhookURL) != "" {
		if webhook, err = CheckWebhook(in.WebhookURL); err != nil {
			return err
		}
	}
	if channel == viaDiscord && webhook == "" {
		return apperr.Invalid("Bitte die Webhook-Adresse eintragen.")
	}
	notifyBackup := old.Backup
	if in.Backup != nil {
		notifyBackup = *in.Backup
	}
	resetCode := old.ResetCode
	if in.ResetCode != nil {
		resetCode = *in.ResetCode
	}
	resetCode = resetCode && channel == viaDiscord // per E-Mail kommt der Code ohnehin
	// Wer den Kanal liest, kommt mit einem Code ins Konto: deshalb nicht ohne Passwort.
	if resetCode && (!old.ResetCode || webhook != old.Webhook) {
		if in.Password == "" {
			return apperr.Invalid("Bitte zur Bestätigung dein aktuelles Passwort eingeben.")
		}
		if s.Confirm == nil {
			return apperr.ErrForbidden
		}
		if !s.Confirm(w, r, userID, in.Password) {
			return nil
		}
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	replaced := found && (webhook != old.Webhook || channel != old.Channel)
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO discord_reminders(user_id, webhook_url, notify_maint,
		notify_todos, notify_tires, send_time, notify_backup, reset_code, channel) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET webhook_url = excluded.webhook_url, notify_maint = excluded.notify_maint,
		notify_todos = excluded.notify_todos, notify_tires = excluded.notify_tires, send_time = excluded.send_time,
		notify_backup = excluded.notify_backup, reset_code = excluded.reset_code, channel = excluded.channel`,
		userID, webhook, in.Maint, in.Todos, in.Tires, in.Time, notifyBackup, resetCode, channel); err != nil {
		return err
	}
	// Eine eingetragene Adresse hebt eine Abschaltung auf.
	if strings.TrimSpace(in.WebhookURL) != "" {
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE discord_reminders SET error = '', warning = '' WHERE user_id = ?`, userID); err != nil {
			return err
		}
	}
	// Eine neue Adresse beginnt von vorn, samt Übersicht.
	if replaced {
		for _, q := range []string{
			`UPDATE discord_reminders SET error = '', warning = '', primed = 0, retry_at = '', attempts = 0, last_run_day = '',
				backup_alert = '', backup_alert_day = '', backup_check_day = '' WHERE user_id = ?`,
			`DELETE FROM discord_sent WHERE user_id = ?`,
		} {
			if _, err := tx.ExecContext(r.Context(), q, userID); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.get(w, r, userID)
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request, userID int64) error {
	for _, q := range []string{`DELETE FROM discord_reminders WHERE user_id = ?`, `DELETE FROM discord_sent WHERE user_id = ?`} {
		if _, err := s.db.ExecContext(r.Context(), q, userID); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) preview(w http.ResponseWriter, r *http.Request, userID int64) error {
	c, _, err := s.load(r.Context(), userID)
	if err != nil {
		return err
	}
	entries, err := s.pending(r.Context(), c, s.now().In(s.location).Format(time.DateOnly))
	if err != nil {
		return err
	}
	messages := []string{}
	for _, m := range build(entries, !c.Primed) {
		if c.Channel == viaEmail {
			m.text = plain(m.text)
		}
		messages = append(messages, m.text)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"messages": messages})
	return nil
}

func (s *Service) test(w http.ResponseWriter, r *http.Request, userID int64) error {
	c, found, err := s.load(r.Context(), userID)
	if err != nil {
		return err
	}
	if !found {
		return errNotConfigured
	}
	if !s.tests.take(userID, s.now()) {
		httpx.WriteError(w, http.StatusTooManyRequests, "Zu viele Testnachrichten. Bitte in ein paar Minuten erneut versuchen.")
		return nil
	}
	if err := s.deliver(r.Context(), c, "**Pistonary:** Testnachricht. Die Erinnerungen kommen hier an."); err != nil {
		httpx.WriteError(w, http.StatusBadGateway, err.Error())
		return nil
	}
	// Ein gelungener Test hebt eine Abschaltung auf.
	if err := s.update(r.Context(), c, `error = '', warning = ''`); err != nil {
		return err
	}
	return s.get(w, r, userID)
}
