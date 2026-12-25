package remind

// Zweiter Weg neben Discord: dieselben Nachrichten als E-Mail.

import (
	"context"
	"errors"
	"strings"
)

const (
	viaDiscord = "discord"
	viaEmail   = "email"
)

var errNoMail = errors.New("Der E-Mail-Versand ist nicht eingerichtet.")

// Mailer verschickt E-Mails an die Adresse eines Kontos (internal/mail).
type Mailer interface {
	Ready(ctx context.Context) bool
	SendTo(ctx context.Context, userID int64, subject, text string) error
}

// deliver schickt text (Discord-Markdown) auf dem gewählten Weg.
func (s *Service) deliver(ctx context.Context, c config, text string) error {
	if c.Channel != viaEmail {
		return s.sender.send(ctx, c.Webhook, text)
	}
	if s.Mail == nil || !s.Mail.Ready(ctx) {
		return errNoMail
	}
	return s.Mail.SendTo(ctx, c.UserID, "Pistonary: Erinnerungen", plain(text)+"\n")
}

// plain entfernt Markdown und die Zeichen aus escape.
func plain(s string) string {
	var b strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		switch {
		case r[i] == '\\' && i+1 < len(r):
			i++
			b.WriteRune(r[i])
		case (r[i] == '*' || r[i] == '_') && i+1 < len(r) && r[i+1] == r[i]:
			i++
		case r[i] == '\u200b' || r[i] == '`':
		default:
			b.WriteRune(r[i])
		}
	}
	return b.String()
}
