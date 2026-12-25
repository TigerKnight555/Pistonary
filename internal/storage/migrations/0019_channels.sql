-- Erinnerungen wahlweise per Discord oder an die E-Mail-Adresse des Kontos. Die
-- Tabelle heißt weiter discord_reminders; bei 'email' ist webhook_url leer.
ALTER TABLE discord_reminders ADD COLUMN channel TEXT NOT NULL DEFAULT 'discord' CHECK (channel IN ('discord', 'email'));

-- Reparaturen gehören zur Wartung; die Art mit freiem Titel sagt das jetzt.
UPDATE maintenance_types SET label = 'Reparatur / Sonstiges' WHERE user_id IS NULL AND key = 'other';
