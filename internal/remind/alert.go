package remind

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/backup"
)

// repeatAfter: So oft erinnert die Meldung an eine weiter scheiternde Sicherung.
const repeatAfter = 7 // Tage

// alertGuard merkt sich je Benutzer den nächsten erlaubten Versuch. Er wirkt auch,
// wenn sich nichts speichern lässt: Eine volle Platte ist ein häufiger Grund für
// gescheiterte Sicherungen, und gerade dann soll die Meldung hinaus, aber nur einmal.
// Nur Tick benutzt ihn.
type alertGuard map[int64]time.Time

// state fasst zusammen, was gerade scheitert.
func state(h backup.Health) string {
	var kinds []string
	if h.Error != "" {
		kinds = append(kinds, "main")
	}
	if h.SecondError != "" {
		kinds = append(kinds, "second")
	}
	return strings.Join(kinds, ",")
}

// alertText liefert die Nachricht oder "", wenn es nichts (Neues) zu melden gibt.
func alertText(c config, h backup.Health, today string, loc *time.Location) string {
	now := state(h)
	if now == "" {
		if c.BackupAlert == "" {
			return ""
		}
		return "**Pistonary: Sicherung**\nDie Sicherung meldet keinen Fehler mehr."
	}
	if now == c.BackupAlert && !repeatDue(c.BackupAlertDay, today) {
		return ""
	}
	lines := []string{"**Pistonary: Sicherung fehlgeschlagen**"}
	if h.Error != "" {
		lines = append(lines, "• Sicherung auf dem Server: "+escape(h.Error))
	}
	if h.SecondError != "" {
		lines = append(lines, "• Kopie ins zweite Ziel: "+escape(h.SecondError))
	}
	last := "Es gibt noch keine erfolgreiche Sicherung."
	if h.LastSuccess != nil {
		last = "Letzte erfolgreiche Sicherung auf dem Server: " + h.LastSuccess.In(loc).Format("02.01.2006, 15:04") + " Uhr."
	}
	return clip(strings.Join(append(lines, last, "Einzelheiten stehen in Pistonary unter System."), "\n"), maxLen)
}

func repeatDue(last, today string) bool {
	from, err1 := time.Parse(time.DateOnly, last)
	to, err2 := time.Parse(time.DateOnly, today)
	return err1 != nil || err2 != nil || to.Sub(from) >= repeatAfter*24*time.Hour
}

// alert meldet Administratoren einmal täglich zur gewählten Uhrzeit, wenn die
// Sicherung scheitert oder wieder gelingt.
func (s *Service) alert(ctx context.Context, c config) error {
	if s.Backup == nil || !c.Admin || !c.Backup || c.Rebaseline {
		return nil
	}
	now := s.now().In(s.location)
	today := now.Format(time.DateOnly)
	if !isDue(config{Time: c.Time, LastRunDay: c.BackupCheckDay}, now) {
		return nil
	}
	if at := s.alerts[c.UserID]; now.Before(at) && at.Sub(now) <= 24*time.Hour {
		return nil
	}
	h, err := s.Backup(ctx)
	if err != nil || !h.Known {
		return err
	}
	text := alertText(c, h, today, s.location)
	const set = `backup_check_day = ?, backup_alert = ?, backup_alert_day = ?`
	if text == "" {
		return s.update(ctx, c, set, today, c.BackupAlert, c.BackupAlertDay)
	}
	s.alerts[c.UserID] = now.Add(24 * time.Hour)
	noted := s.update(ctx, c, set, today, state(h), today)
	if noted != nil {
		log.Printf("Meldung zur Sicherung für Benutzer %d nicht vermerkt: %v", c.UserID, noted)
	}
	cause := s.sender.send(ctx, c.Webhook, text)
	if cause == nil {
		if noted == nil { // sonst sperrt nur der Eintrag in alerts die Wiederholung
			delete(s.alerts, c.UserID)
		}
		return s.update(ctx, c, `warning = '', last_sent_at = ?`, now.UTC().Format(time.RFC3339))
	}
	// Nicht angekommen: Der alte Stand gilt weiter, in einer Stunde folgt der
	// nächste Versuch, nach einem Neustart gleich.
	delay := retryDelay
	var rl rateLimited
	if errors.As(cause, &rl) {
		delay = max(rl.after, poll)
	}
	s.alerts[c.UserID] = now.Add(delay)
	keep := context.WithoutCancel(ctx)
	if err := s.update(keep, c, set, c.BackupCheckDay, c.BackupAlert, c.BackupAlertDay); err != nil {
		return err
	}
	switch {
	case ctx.Err() != nil:
		return nil
	case errors.Is(cause, errGone):
		return s.update(ctx, c, `error = ?, warning = ''`, cause.Error())
	}
	return s.update(ctx, c, `warning = ?`, cause.Error())
}
