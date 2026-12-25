package remind

// Nachrichten zu „Passwort vergessen“.

import (
	"context"
	"errors"
	"log"

	"github.com/TigerKnight555/Pistonary/internal/auth"
)

// SendCode schickt einen Einmal-Code an den eigenen Kanal, wenn der Benutzer das
// eingeschaltet hat (auth.CodeSender).
func (s *Service) SendCode(ctx context.Context, u auth.User, issue func() string) (sent bool, err error) {
	c, found, err := s.load(ctx, u.ID)
	if err != nil || !found || c.Channel != viaDiscord || !c.ResetCode || c.Error != "" {
		return false, err
	}
	code := issue()
	if code == "" {
		return true, nil
	}
	err = s.sender.send(ctx, c.Webhook, "**Pistonary: Passwort vergessen**\nDein Code: `"+code+
		"`\nEr gilt 15 Minuten. Warst du das nicht, ignoriere die Nachricht; dein Passwort bleibt unverändert.")
	return err == nil, err
}

// TellAdmins meldet den anderen Admins mit Erinnerungen, dass jemand Hilfe braucht.
func (s *Service) TellAdmins(ctx context.Context, u auth.User) error {
	configs, err := s.active(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, c := range configs {
		if !c.Admin || c.UserID == u.ID {
			continue
		}
		if err := s.deliver(ctx, c, "**Pistonary: Passwort vergessen**\n"+escape(clip(u.Name, 100))+" ("+escape(u.Email)+
			") braucht ein neues Passwort. Setzen kannst du es unter System, Benutzer. Frag vorher nach, ob die Anfrage echt ist."); err != nil {
			log.Printf("Anfrage nicht an Benutzer %d gemeldet", c.UserID)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
