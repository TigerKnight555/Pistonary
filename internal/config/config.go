// Package config liest die Konfiguration aus Umgebungsvariablen.
package config

import (
	"log"
	"net/netip"
	"strings"
)

type Config struct {
	Addr          string // Listen-Adresse, z. B. ":8080"
	DataDir       string // Verzeichnis für Datenbank und Uploads
	AllowSignup   bool   // Registrierung neuer Konten erlaubt
	SecureCookies bool   // Session-Cookie nur über HTTPS senden
	UpdateRepo    string // GitHub-Repo für den Release-Check ("owner/name")
	GitHubToken   string // optional, nur für private Repos oder Rate-Limits
	SignalDir     string // Ordner für die Signaldatei an den Host-Watcher; leer = Selbst-Update aus
	UpdateAPI     string // GitHub-API-Basis (nur für Tests überschreiben)
	BackupDir     string // optionales zweites Ziel für Sicherungen
	// TrustedProxies: Reverse-Proxys, deren X-Forwarded-For gilt (leer = keiner).
	TrustedProxies []netip.Prefix
}

// FromEnv baut die Konfiguration; get ist in Produktion os.Getenv.
func FromEnv(get func(string) string) Config {
	c := Config{Addr: ":8080", DataDir: "./data", AllowSignup: true,
		UpdateRepo: "TigerKnight555/Pistonary", UpdateAPI: "https://api.github.com"}
	if v := get("PISTONARY_ADDR"); v != "" {
		c.Addr = v
	}
	if v := get("PISTONARY_DATA_DIR"); v != "" {
		c.DataDir = v
	}
	c.AllowSignup = parseBool("PISTONARY_ALLOW_SIGNUP", get("PISTONARY_ALLOW_SIGNUP"), c.AllowSignup)
	c.SecureCookies = parseBool("PISTONARY_SECURE_COOKIES", get("PISTONARY_SECURE_COOKIES"), c.SecureCookies)
	if v := get("PISTONARY_UPDATE_REPO"); v != "" {
		c.UpdateRepo = v
	}
	if v := get("PISTONARY_UPDATE_API"); v != "" {
		c.UpdateAPI = v
	}
	c.SignalDir = get("PISTONARY_SIGNAL_DIR")
	c.BackupDir = get("PISTONARY_BACKUP_DIR")
	c.GitHubToken = get("PISTONARY_GITHUB_TOKEN")
	c.TrustedProxies = parsePrefixes("PISTONARY_TRUSTED_PROXIES", get("PISTONARY_TRUSTED_PROXIES"))
	return c
}

// parsePrefixes liest IP-Adressen und CIDR-Netze, durch Komma getrennt.
// Unlesbares wird gewarnt und ausgelassen.
func parsePrefixes(name, v string) []netip.Prefix {
	var out []netip.Prefix
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		if a, err := netip.ParseAddr(s); err == nil {
			a = a.Unmap()
			out = append(out, netip.PrefixFrom(a, a.BitLen()))
		} else if p, err := netip.ParsePrefix(s); err == nil {
			out = append(out, p.Masked())
		} else {
			log.Printf("Warnung: %s: %q ist weder IP-Adresse noch Netz und wird ignoriert", name, s)
		}
	}
	return out
}

// parseBool erkennt Wahr- und Falschwerte ausdrücklich. Leer oder unbekannt
// behält def (unbekannte Werte werden gewarnt), damit ein Tippfehler wie
// "flase" nicht stillschweigend etwas ein- oder ausschaltet.
func parseBool(name, v string, def bool) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	switch s {
	case "":
		return def
	case "1", "true", "yes", "ja", "on":
		return true
	case "0", "false", "no", "nein", "off":
		return false
	}
	log.Printf("Warnung: %s=%q nicht erkannt, verwende Standardwert %v", name, v, def)
	return def
}
