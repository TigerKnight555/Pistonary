-- Server-Einstellungen und Protokollstände (derzeit nur die Sicherung). Die Werte
-- sind Text; Typen, Grenzen und Standardwerte prüft Go (internal/backup).
CREATE TABLE app_settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
