package auth

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

const (
	maxAttempts = 10
	window      = 15 * time.Minute
)

// limiter bremst das Durchprobieren von Passwörtern: höchstens maxAttempts
// Versuche je Schlüssel in window; eine richtige Eingabe setzt zurück. Der
// Zähler lebt nur im Speicher.
type limiter struct {
	mu   sync.Mutex
	hits map[string]attempts
}

type attempts struct {
	n     int
	until time.Time
}

// take zählt den Versuch schon vor der Prüfung, damit gleichzeitige Anfragen
// die Grenze nicht umgehen.
func (l *limiter) take(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = map[string]attempts{}
	}
	if len(l.hits) > 1000 {
		for k, a := range l.hits {
			if !now.Before(a.until) {
				delete(l.hits, k)
			}
		}
	}
	a := l.hits[key]
	if !now.Before(a.until) {
		a = attempts{until: now.Add(window)}
	}
	a.n++
	l.hits[key] = a
	return a.n <= maxAttempts
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

// limitKey bindet den Zähler an Konto und Absender: Fremde können so niemanden
// aussperren.
func limitKey(r *http.Request, account string) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return account + "|" + host
}

func (h *Handler) allow(w http.ResponseWriter, key string) bool {
	if h.limit.take(key, h.Store.now()) {
		return true
	}
	httpx.WriteError(w, http.StatusTooManyRequests, "Zu viele Versuche. Bitte in 15 Minuten erneut versuchen.")
	return false
}
