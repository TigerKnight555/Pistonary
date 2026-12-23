package auth

import (
	"crypto/sha256"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

const (
	maxAttempts  = 10 // je Konto und Absender
	maxPerSender = 60 // Anmeldungen und Registrierungen je Absender
	window       = 15 * time.Minute
	maxKeys      = 10000
)

// limiter bremst das Durchprobieren von Passwörtern: höchstens max Versuche je
// Schlüssel in window. Der Zähler lebt nur im Speicher; jeder Eintrag ist klein
// (der Schlüssel als SHA-256) und ihre Zahl begrenzt.
type limiter struct {
	mu   sync.Mutex
	size int // 0 = maxKeys
	hits map[[sha256.Size]byte]attempts
}

type attempts struct {
	n     int
	until time.Time
}

// take zählt den Versuch schon vor der Prüfung, damit gleichzeitige Anfragen
// die Grenze nicht umgehen.
func (l *limiter) take(key string, max int, now time.Time) bool {
	k := sha256.Sum256([]byte(key))
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = map[[sha256.Size]byte]attempts{}
	}
	a, known := l.hits[k]
	if !known && !l.makeRoom(max, now) {
		return false
	}
	if !now.Before(a.until) {
		a = attempts{until: now.Add(window)}
	}
	a.n++
	l.hits[k] = a
	return a.n <= max
}

// makeRoom sorgt für einen freien Platz. Zuerst fallen abgelaufene Einträge
// weg, dann der mit den wenigsten Versuchen. Gesperrte bleiben: sonst höbe eine
// Flut neuer Schlüssel die Sperre auf.
func (l *limiter) makeRoom(max int, now time.Time) bool {
	size := l.size
	if size == 0 {
		size = maxKeys
	}
	if len(l.hits) < size {
		return true
	}
	var victim [sha256.Size]byte
	least := max
	for k, a := range l.hits {
		if !now.Before(a.until) {
			delete(l.hits, k)
		} else if a.n < least {
			victim, least = k, a.n
		}
	}
	if len(l.hits) < size {
		return true
	}
	if least == max {
		return false
	}
	delete(l.hits, victim)
	return true
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, sha256.Sum256([]byte(key)))
}

// sender ist die Adresse, von der die Anfrage kommt. X-Forwarded-For zählt nur,
// wenn die Gegenstelle ein eingetragener Proxy ist, und dann von rechts der
// erste Eintrag, der selbst keiner ist (alles davor kann der Absender erfinden).
func (h *Handler) sender(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	addr = addr.Unmap()
	if h.trusted(addr) {
		entries := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		for i := len(entries) - 1; i >= 0; i-- {
			a, ok := parseForwarded(entries[i])
			if !ok {
				break
			}
			if !h.trusted(a) {
				addr = a
				break
			}
		}
	}
	// Einem Anschluss gehört bei IPv6 meist ein ganzes /64.
	if addr.Is6() {
		p, _ := addr.WithZone("").Prefix(64)
		return p.String()
	}
	return addr.String()
}

func (h *Handler) trusted(a netip.Addr) bool {
	for _, p := range h.TrustedProxies {
		if p.Contains(a.WithZone("")) {
			return true
		}
	}
	return false
}

// parseForwarded liest einen Eintrag, mit oder ohne Port.
func parseForwarded(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(s)
	if a, err := netip.ParseAddr(s); err == nil {
		return a.Unmap(), true
	}
	ap, err := netip.ParseAddrPort(s)
	return ap.Addr().Unmap(), err == nil
}

// limitKey bindet den Zähler an Konto und Absender, damit Fremde niemanden
// aussperren. Das setzt voraus, dass die Absender unterscheidbar sind: hinter
// einem Reverse-Proxy nur mit TrustedProxies. space trennt die Arten.
func (h *Handler) limitKey(r *http.Request, space, account string) string {
	return space + "|" + h.sender(r) + "|" + account
}

func (h *Handler) allow(w http.ResponseWriter, l *limiter, key string, max int) bool {
	if l.take(key, max, h.Store.now()) {
		return true
	}
	httpx.WriteError(w, http.StatusTooManyRequests, "Zu viele Versuche. Bitte in 15 Minuten erneut versuchen.")
	return false
}

// Limiter ist dieselbe Bremse für andere Pakete; der Nullwert ist bereit.
type Limiter struct{ l limiter }

// Take zählt den Versuch und meldet, ob er innerhalb von max liegt.
func (l *Limiter) Take(key string, max int, now time.Time) bool { return l.l.take(key, max, now) }
