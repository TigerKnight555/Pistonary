package backup

import (
	"context"
	"errors"
	"syscall"
	"time"
)

// Health ist der Stand der Sicherung für die Benachrichtigung.
type Health struct {
	Known       bool   // false: abgeschaltet oder gerade in Arbeit, nichts melden
	Error       string // letzter Lauf im Hauptziel
	SecondError string // letzte Kopie ins zweite Ziel
	LastSuccess *time.Time
}

func (s *Service) Health(ctx context.Context) (Health, error) {
	set, res, err := s.store.load(ctx)
	if err != nil {
		return Health{}, err
	}
	h := Health{Known: set.Enabled && !s.running.Load(), Error: res.Error, LastSuccess: res.LastSuccess}
	if s.SecondDir != "" {
		second, err := s.store.loadSecond(ctx)
		if err != nil {
			return Health{}, err
		}
		h.SecondError = second.Error
		if second.Error == msgUnfinish && s.copying.Load() {
			h.Known = false
		}
	}
	return h, nil
}

// unreachable sind die Fehler eines ausgeschalteten oder getrennten Netzlaufwerks.
var unreachable = []error{syscall.ENODEV, syscall.ENXIO, syscall.EHOSTDOWN, syscall.EHOSTUNREACH, syscall.ENETUNREACH,
	syscall.ENOTCONN, syscall.ECONNREFUSED, syscall.ECONNRESET, syscall.ECONNABORTED, syscall.ETIMEDOUT, syscall.ESTALE, syscall.EIO}

// secondError übersetzt Fehler des zweiten Ziels für die Oberfläche.
func secondError(err error) string {
	for _, e := range unreachable {
		if errors.Is(err, e) {
			return "Das zweite Ziel ist nicht erreichbar (ist das Netzlaufwerk eingeschaltet?)."
		}
	}
	return publicError(err)
}
