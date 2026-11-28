ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1));

-- Bestehende Installation: der älteste Benutzer wird Admin.
UPDATE users SET is_admin = 1 WHERE id = (SELECT MIN(id) FROM users);
