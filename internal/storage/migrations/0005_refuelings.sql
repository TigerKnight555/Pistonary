-- Tankungen. Abgeleitete Werte (Verbrauch, Kosten je 100 km, Literpreis) werden
-- nie gespeichert, sondern in internal/fuel berechnet.
CREATE TABLE refuelings (
	id          INTEGER PRIMARY KEY,
	car_id      INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	date        TEXT NOT NULL,
	liters      REAL NOT NULL CHECK (liters > 0),
	price_cents INTEGER NOT NULL CHECK (price_cents >= 0),
	mileage_km  REAL NOT NULL CHECK (mileage_km >= 0),
	partial     INTEGER NOT NULL DEFAULT 0 CHECK (partial IN (0, 1)),
	missed      INTEGER NOT NULL DEFAULT 0 CHECK (missed IN (0, 1)),
	grade       TEXT NOT NULL DEFAULT '',
	station     TEXT NOT NULL DEFAULT '',
	notes       TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_refuelings_car_date ON refuelings(car_id, date);
