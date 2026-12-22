package backup

import (
	"context"
	"errors"
	"log"
	"time"
)

const (
	startDelay = 3 * time.Minute // nachholen erst, wenn der Server läuft
	overdue    = 26 * time.Hour
	retryAfter = time.Hour
	maxPerDay  = 3
	poll       = time.Minute // fängt Uhrsprünge und Zeitumstellungen ab
)

// after ist die Zeitschaltuhr; Tests ersetzen sie.
var after = time.After

// occurrence liefert den ersten Zeitpunkt HH:MM (Ortszeit) nach t. time.Date
// sorgt dafür, dass es je Kalendertag genau einen gibt, auch bei der
// Zeitumstellung.
func occurrence(t time.Time, hour, minute int, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	c := time.Date(y, m, d, hour, minute, 0, 0, loc)
	if !c.After(t) {
		c = time.Date(y, m, d+1, hour, minute, 0, 0, loc)
	}
	return c
}

// next ist der Zeitpunkt des nächsten Laufs; liegt er in der Vergangenheit, ist
// er fällig. Null, wenn die Sicherung abgeschaltet ist.
func (s *Service) next(set Settings, res Result) time.Time {
	if !set.Enabled {
		return time.Time{}
	}
	hour, minute, err := set.clock()
	if err != nil {
		return time.Time{}
	}
	now, earliest := s.Now(), s.started.Add(startDelay)
	notBefore := func(t time.Time) time.Time {
		if t.Before(earliest) {
			return earliest
		}
		return t
	}
	if res.Error != "" && res.LastAttempt != nil {
		if res.Failures >= maxPerDay && res.FailDay == now.In(s.Location).Format(time.DateOnly) {
			y, m, d := now.In(s.Location).Date()
			return occurrence(time.Date(y, m, d+1, 0, 0, 0, 0, s.Location).Add(-time.Nanosecond), hour, minute, s.Location)
		}
		if res.Failures < maxPerDay {
			return notBefore(res.LastAttempt.Add(retryAfter))
		}
		// Am Folgetag nach drei Fehlversuchen: zur gewohnten Zeit.
		return notBefore(occurrence(*res.LastAttempt, hour, minute, s.Location))
	}
	if res.LastSuccess == nil || now.Sub(*res.LastSuccess) > overdue {
		return earliest
	}
	return notBefore(occurrence(*res.LastSuccess, hour, minute, s.Location))
}

// Schedule führt die Sicherungen aus, bis ctx endet.
func (s *Service) Schedule(ctx context.Context) {
	var hold time.Time // nach einem Lauf, dessen Ausgang nicht gespeichert wurde
	for ctx.Err() == nil {
		wait := poll
		set, res, err := s.store.load(ctx)
		if err != nil {
			log.Printf("Sicherung: Einstellungen lesen: %v", err)
		} else if next := s.next(set, res); !next.IsZero() && !s.Now().Before(hold) {
			if d := next.Sub(s.Now()); d <= 0 {
				// Fehler stehen im Status; ErrBusy wird in einer Minute erneut geprüft.
				err := s.Run(ctx)
				if err == nil {
					continue
				}
				if errors.Is(err, errNotRecorded) {
					hold = s.Now().Add(retryAfter)
				}
			} else if d < wait {
				wait = d
			}
		}
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-after(wait):
		}
	}
}
