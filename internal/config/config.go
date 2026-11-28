// Package config liest die Konfiguration aus Umgebungsvariablen.
package config

import "strings"

type Config struct {
	Addr          string // Listen-Adresse, z. B. ":8080"
	DataDir       string // Verzeichnis für Datenbank und Uploads
	AllowSignup   bool   // Registrierung neuer Konten erlaubt
	SecureCookies bool   // Session-Cookie nur über HTTPS senden
}

// FromEnv baut die Konfiguration; get ist in Produktion os.Getenv.
func FromEnv(get func(string) string) Config {
	c := Config{Addr: ":8080", DataDir: "./data", AllowSignup: true}
	if v := get("PISTONARY_ADDR"); v != "" {
		c.Addr = v
	}
	if v := get("PISTONARY_DATA_DIR"); v != "" {
		c.DataDir = v
	}
	if v := get("PISTONARY_ALLOW_SIGNUP"); v != "" {
		c.AllowSignup = parseBool(v)
	}
	if v := get("PISTONARY_SECURE_COOKIES"); v != "" {
		c.SecureCookies = parseBool(v)
	}
	return c
}

func parseBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "ja", "on":
		return true
	}
	return false
}
