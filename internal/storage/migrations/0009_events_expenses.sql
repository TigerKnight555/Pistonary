-- Ereignisse (Reparatur, Umbau, Unfall …) und sonstige Kosten je Fahrzeug.
-- Die Ereignistypen prüft Go (internal/logbook), damit neue ohne Tabellen-Umbau dazukommen.
CREATE TABLE events (
	id          INTEGER PRIMARY KEY,
	car_id      INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	title       TEXT NOT NULL,
	type        TEXT NOT NULL,
	date        TEXT NOT NULL,
	mileage_km  REAL,
	cost_cents  INTEGER CHECK (cost_cents >= 0),
	description TEXT NOT NULL DEFAULT '',
	notes       TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_events_car_date ON events(car_id, date);

CREATE TABLE expenses (
	id           INTEGER PRIMARY KEY,
	car_id       INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	date         TEXT NOT NULL,
	description  TEXT NOT NULL,
	category     TEXT NOT NULL DEFAULT '',
	amount_cents INTEGER NOT NULL CHECK (amount_cents >= 0),
	notes        TEXT NOT NULL DEFAULT '',
	created_at   TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_expenses_car_date ON expenses(car_id, date);
