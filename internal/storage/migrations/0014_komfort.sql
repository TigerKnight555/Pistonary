-- Phase 10 "Komfort", Teil B: Discord-Erinnerungen, Kalender-Feed und
-- Wiederholungsschlüssel für offline erfasste Tankungen.

-- Die Webhook-Adresse ist ein Geheimnis: sie verlässt den Server nur an Discord.
CREATE TABLE discord_reminders (
	user_id      INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	webhook_url  TEXT NOT NULL,
	notify_maint INTEGER NOT NULL DEFAULT 1 CHECK (notify_maint IN (0, 1)),
	notify_todos INTEGER NOT NULL DEFAULT 1 CHECK (notify_todos IN (0, 1)),
	notify_tires INTEGER NOT NULL DEFAULT 1 CHECK (notify_tires IN (0, 1)),
	send_time    TEXT NOT NULL DEFAULT '08:00', -- HH:MM, Zeitzone des Servers
	error        TEXT NOT NULL DEFAULT '',      -- gesetzt = abgeschaltet
	warning      TEXT NOT NULL DEFAULT '',      -- letzter Fehlversuch
	primed       INTEGER NOT NULL DEFAULT 0 CHECK (primed IN (0, 1)),
	rebaseline   INTEGER NOT NULL DEFAULT 0 CHECK (rebaseline IN (0, 1)),
	last_run_day TEXT NOT NULL DEFAULT '',
	retry_at     TEXT NOT NULL DEFAULT '',
	attempts     INTEGER NOT NULL DEFAULT 0,
	last_sent_at TEXT NOT NULL DEFAULT '',
	created_at   TEXT NOT NULL DEFAULT (datetime('now'))
);

-- Was schon gemeldet wurde: je Eintrag und Fälligkeitszyklus die höchste Stufe
-- (1 = bald fällig, 2 = überfällig).
CREATE TABLE discord_sent (
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	item_key   TEXT NOT NULL,
	cycle      TEXT NOT NULL,
	stage      INTEGER NOT NULL CHECK (stage IN (1, 2)),
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	PRIMARY KEY (user_id, item_key, cycle)
);

-- Vom Token der Kalender-Adresse liegt nur der SHA-256 vor.
CREATE TABLE calendar_feeds (
	user_id    INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	token_hash TEXT NOT NULL UNIQUE,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

ALTER TABLE refuelings ADD COLUMN idem_key TEXT;
CREATE UNIQUE INDEX idx_refuelings_idem ON refuelings(car_id, idem_key);
