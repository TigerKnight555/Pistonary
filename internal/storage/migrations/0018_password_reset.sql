-- Passwort vergessen: offene Anfrage an die Admins (UTC, NULL = keine).
ALTER TABLE users ADD COLUMN reset_requested_at TEXT;
-- Einmal-Code an den eigenen Discord-Kanal: nur auf ausdrücklichen Wunsch.
ALTER TABLE discord_reminders ADD COLUMN reset_code INTEGER NOT NULL DEFAULT 0 CHECK (reset_code IN (0, 1));
