package backup

import (
	"net/http"
	"strings"

	"github.com/TigerKnight555/Pistonary/internal/httpx"
)

// Guard weist schreibende Anfragen ab, sobald eine Wiederherstellung den
// jetzigen Stand sichert: Was danach käme, ginge mit dem Neustart verloren. Die
// Sicherungs-API selbst regelt das über s.op, nur ihre Einstellungen nicht.
func (s *Service) Guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/system/backup/") && r.URL.Path != "/api/system/backup/settings" {
			next.ServeHTTP(w, r)
			return
		}
		s.writes.RLock()
		defer s.writes.RUnlock()
		if s.frozen.Load() {
			w.Header().Set("Retry-After", "30")
			httpx.WriteError(w, http.StatusServiceUnavailable,
				"Eine Wiederherstellung läuft, Änderungen sind gerade nicht möglich. Bitte gleich noch einmal versuchen.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// freeze sperrt neue Schreibvorgänge und wartet laufende ab.
func (s *Service) freeze() (thaw func()) {
	s.frozen.Store(true)
	s.writes.Lock()
	s.writes.Unlock() // nur warten
	return func() { s.frozen.Store(false) }
}
