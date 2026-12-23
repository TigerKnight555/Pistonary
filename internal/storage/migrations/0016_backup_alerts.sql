-- Discord-Meldung an Administratoren, wenn die Sicherung fehlschlägt.
ALTER TABLE discord_reminders ADD COLUMN notify_backup INTEGER NOT NULL DEFAULT 1 CHECK (notify_backup IN (0, 1));
-- Zuletzt gemeldeter Zustand ('' = in Ordnung, sonst 'main', 'second' oder beide)
-- und sein Tag; backup_check_day ist der Tag der letzten Prüfung.
ALTER TABLE discord_reminders ADD COLUMN backup_alert TEXT NOT NULL DEFAULT '';
ALTER TABLE discord_reminders ADD COLUMN backup_alert_day TEXT NOT NULL DEFAULT '';
ALTER TABLE discord_reminders ADD COLUMN backup_check_day TEXT NOT NULL DEFAULT '';
