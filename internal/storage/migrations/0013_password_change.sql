-- Vom Admin gesetzte Passwörter müssen bei der nächsten Anmeldung geändert werden.
ALTER TABLE users ADD COLUMN must_change_password INTEGER NOT NULL DEFAULT 0;
